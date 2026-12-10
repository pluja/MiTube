// Package lowpriority runs long jobs (ffmpeg's copies, face scans, sound for
// subtitles; reading whole files) below MiTube's own priority, for the CPU
// and the disk: the pages people are looking at come first. With nothing
// else to do, a job runs as fast as ever.
package lowpriority

import (
	"log"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
)

const (
	niceness = 10
	// ioprio_set(2): the lowest level of the normal ("best effort") class.
	// The idle class could wait forever on a busy disk.
	ioprioWhoProcess = 1
	ioprioBestEffort = 2 << 13
	ioprioLowest     = 7
)

var warnOnce sync.Once

// Start is cmd.Start, with the process and every thread it makes at low
// priority from the first instruction. A new process takes them from the
// thread that starts it, so that's done from a thread of its own, lowered
// first. That thread is never unlocked: it ends with its goroutine, and its
// lower priority with it.
func Start(cmd *exec.Cmd) error {
	started := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		lowerThisThread()
		started <- cmd.Start()
	}()
	return <-started
}

// Run is fn, on a thread of its own lowered first, for slow work MiTube
// does itself. That thread is never unlocked either.
func Run(fn func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		lowerThisThread()
		fn()
	}()
	<-done
}

// A job that can't be lowered (an unusual kernel or sandbox) still runs.
func lowerThisThread() {
	tid := syscall.Gettid()
	err := syscall.Setpriority(syscall.PRIO_PROCESS, tid, niceness)
	if _, _, errno := syscall.Syscall(syscall.SYS_IOPRIO_SET, ioprioWhoProcess, uintptr(tid), ioprioBestEffort|ioprioLowest); err == nil && errno != 0 {
		err = errno
	}
	if err != nil {
		warnOnce.Do(func() { log.Printf("lowpriority: running jobs at normal priority: %v", err) })
	}
}
