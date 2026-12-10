package picsearch

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"os"
	"path/filepath"

	"mitube/internal/atomicfile"
)

// The file is a header, then a record for each video, appended as the
// video is indexed: a video indexed again, or gone from the library, leaves
// its old record behind until the file is written afresh without them.
//
//	header  the line "MiTube picture fingerprints 1", then uint16 numbers
//	        per fingerprint, uint16 length of the model's name, the name
//	record  uint32 length of the rest, uint32 its CRC-32 (IEEE), then
//	        uint16 length of the video's ID, the ID, float32 the video's
//	        length in seconds, uint32 frames, and for each frame: float32
//	        seconds into the video, float32 scale, the fingerprint's int8s
//
// Numbers are little-endian. Records are appended rather than the file
// rewritten with atomicfile, which would mean hundreds of megabytes per
// video; their checksums show a record cut short by a crash.
const header = "MiTube picture fingerprints 1\n"

const maxRecord = 64 << 20 // far more than maxFrames fingerprints of the longest kind

// video is a video's fingerprints, one per frame kept. Once searchable,
// it doesn't change.
type video struct {
	id      string
	length  float32   // seconds: the video's when its frames were taken
	at      []float32 // seconds into the video, of each frame
	scale   []float32 // of each frame's fingerprint
	numbers []int8    // the frames' fingerprints, one after another
	size    int64     // bytes of its record in the file
}

func (v *video) add(at float32, f fingerprint) {
	v.at = append(v.at, at)
	v.scale = append(v.scale, f.scale)
	v.numbers = append(v.numbers, f.numbers...)
}

// dims is the numbers in each fingerprint; 0 without frames.
func (v *video) dims() int {
	if len(v.at) == 0 {
		return 0
	}
	return len(v.numbers) / len(v.at)
}

// store is the file. The service makes one change to it at a time.
type store struct {
	file  string
	model string
	dims  int   // numbers per fingerprint; 0 until the file is made
	size  int64 // of the file
}

// load reads the file, keeping each video's latest record. wasted is the
// bytes of the records replaced. A damaged end, left by a crash, is
// dropped, and damage says what was wrong with it: then the file must be
// written afresh before anything is added.
func (st *store) load() (videos map[string]*video, wasted int64, damage, err error) {
	videos = map[string]*video{}
	f, err := os.Open(st.file)
	if errors.Is(err, os.ErrNotExist) {
		return videos, 0, nil, nil
	}
	if err != nil {
		return nil, 0, nil, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	if err := st.readHeader(r); err != nil {
		return nil, 0, nil, fmt.Errorf("%s: %w", st.file, err)
	}
	for {
		v, err := readRecord(r, st.dims)
		if err == io.EOF {
			return videos, wasted, nil, nil
		}
		if err != nil {
			return videos, wasted, err, nil
		}
		if old := videos[v.id]; old != nil {
			wasted += old.size
		}
		videos[v.id] = v
		st.size += v.size
	}
}

func (st *store) readHeader(r *bufio.Reader) error {
	line, err := r.ReadString('\n')
	if err != nil || line != header {
		return errors.New("not a file of picture fingerprints, or of another version")
	}
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return errors.New("its header is cut short")
	}
	name := make([]byte, binary.LittleEndian.Uint16(head[2:]))
	if _, err := io.ReadFull(r, name); err != nil {
		return errors.New("its header is cut short")
	}
	if string(name) != st.model {
		return fmt.Errorf("it holds fingerprints of %s, not %s", name, st.model)
	}
	st.dims = int(binary.LittleEndian.Uint16(head[:]))
	st.size = int64(len(header) + len(head) + len(name))
	return nil
}

func (st *store) header() []byte {
	b := append([]byte(header), 0, 0, 0, 0)
	binary.LittleEndian.PutUint16(b[len(header):], uint16(st.dims))
	binary.LittleEndian.PutUint16(b[len(header)+2:], uint16(len(st.model)))
	return append(b, st.model...)
}

// readRecord: io.EOF at the end of the file, another error at a damaged
// record.
func readRecord(r io.Reader, dims int) (*video, error) {
	var head [8]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		if err == io.EOF {
			return nil, err
		}
		return nil, errors.New("a record is cut short")
	}
	n := binary.LittleEndian.Uint32(head[:])
	if n > maxRecord {
		return nil, errors.New("a record is too long")
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, errors.New("a record is cut short")
	}
	if crc32.ChecksumIEEE(payload) != binary.LittleEndian.Uint32(head[4:]) {
		return nil, errors.New("a record is damaged")
	}
	v, ok := decode(payload, dims)
	if !ok {
		return nil, errors.New("a record doesn't add up")
	}
	v.size = int64(len(head)) + int64(n)
	return v, nil
}

func decode(payload []byte, dims int) (*video, bool) {
	d := decoder{b: payload}
	v := &video{id: string(d.take(d.uint16())), length: d.float32()}
	frames := int(d.uint32())
	if d.short || len(d.b) != frames*(8+dims) {
		return nil, false
	}
	v.at, v.scale, v.numbers = make([]float32, frames), make([]float32, frames), make([]int8, frames*dims)
	for i := range frames {
		v.at[i], v.scale[i] = d.float32(), d.float32()
		for j, x := range d.take(dims) {
			v.numbers[i*dims+j] = int8(x)
		}
	}
	return v, true
}

// decoder reads a record's fields in turn; past its end, short is set.
type decoder struct {
	b     []byte
	short bool
}

func (d *decoder) take(n int) []byte {
	if d.short || len(d.b) < n {
		d.short = true
		return nil
	}
	out := d.b[:n]
	d.b = d.b[n:]
	return out
}

func (d *decoder) uint16() int {
	if b := d.take(2); b != nil {
		return int(binary.LittleEndian.Uint16(b))
	}
	return 0
}

func (d *decoder) uint32() uint32 {
	if b := d.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (d *decoder) float32() float32 { return math.Float32frombits(d.uint32()) }

func (v *video) record() []byte {
	le := binary.LittleEndian
	b := make([]byte, 8, 8+2+len(v.id)+8+len(v.at)*8+len(v.numbers))
	b = le.AppendUint16(b, uint16(len(v.id)))
	b = append(b, v.id...)
	b = le.AppendUint32(b, math.Float32bits(v.length))
	b = le.AppendUint32(b, uint32(len(v.at)))
	dims := v.dims()
	for i := range v.at {
		b = le.AppendUint32(b, math.Float32bits(v.at[i]))
		b = le.AppendUint32(b, math.Float32bits(v.scale[i]))
		for _, x := range v.numbers[i*dims : (i+1)*dims] {
			b = append(b, byte(x))
		}
	}
	le.PutUint32(b, uint32(len(b)-8))
	le.PutUint32(b[4:], crc32.ChecksumIEEE(b[8:]))
	return b
}

// add appends a video's record, and sets its size. The file is made with
// the first fingerprints: before them, how long they are isn't known, and
// a video without frames is kept in memory only.
func (st *store) add(v *video) error {
	dims := v.dims()
	switch {
	case st.dims == 0 && dims == 0:
		return nil
	case st.dims == 0:
		if err := os.MkdirAll(filepath.Dir(st.file), 0o700); err != nil {
			return err
		}
		st.dims = dims
		h := st.header()
		if err := atomicfile.Write(st.file, h, 0o600); err != nil {
			st.dims = 0
			return err
		}
		st.size = int64(len(h))
	case dims != 0 && dims != st.dims:
		return fmt.Errorf("%w: fingerprints of %d numbers, where %d before", errService, dims, st.dims)
	}
	rec := v.record()
	f, err := os.OpenFile(st.file, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	_, err = f.Write(rec)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	v.size = int64(len(rec))
	st.size += v.size
	return nil
}

// rewrite writes the file afresh with only these videos' records.
func (st *store) rewrite(videos []*video) error {
	if st.dims == 0 {
		return nil
	}
	size := int64(0)
	err := atomicfile.Create(st.file, 0o600, func(w io.Writer) error {
		bw := bufio.NewWriterSize(w, 1<<20)
		h := st.header()
		bw.Write(h)
		size += int64(len(h))
		for _, v := range videos {
			if v.size == 0 {
				continue // kept in memory only
			}
			bw.Write(v.record())
			size += v.size
		}
		return bw.Flush()
	})
	if err != nil {
		return err
	}
	st.size = size
	return nil
}
