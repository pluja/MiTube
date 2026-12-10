//go:build linux

package lowpriority

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestJobsStartBelowMiTube(t *testing.T) {
	cmd := exec.Command("sleep", "5")
	if err := Start(cmd); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	if got := niceOf(t, cmd.Process.Pid); got != niceness {
		t.Errorf("job's nice is %d, want %d", got, niceness)
	}
	prio, _, errno := syscall.Syscall(syscall.SYS_IOPRIO_GET, ioprioWhoProcess, uintptr(cmd.Process.Pid), 0)
	if errno != 0 || prio != ioprioBestEffort|ioprioLowest {
		t.Errorf("job's disk priority is %#x (%v), want %#x", prio, errno, ioprioBestEffort|ioprioLowest)
	}
}

func TestWorkRunsBelowMiTube(t *testing.T) {
	var stat []byte
	var err error
	var prio uintptr
	var errno syscall.Errno
	Run(func() { // t.Fatal is for the test's own goroutine
		tid := syscall.Gettid()
		stat, err = os.ReadFile("/proc/" + strconv.Itoa(tid) + "/stat")
		prio, _, errno = syscall.Syscall(syscall.SYS_IOPRIO_GET, ioprioWhoProcess, uintptr(tid), 0)
	})
	if err != nil {
		t.Fatal(err)
	}
	if nice := niceIn(stat); nice != niceness {
		t.Errorf("work's nice is %d, want %d", nice, niceness)
	}
	if errno != 0 || prio != ioprioBestEffort|ioprioLowest {
		t.Errorf("work's disk priority is %#x (%v), want %#x", prio, errno, ioprioBestEffort|ioprioLowest)
	}
}

// The lowered threads end with their jobs: what MiTube starts the usual
// way, on any thread it still uses, runs at its own priority.
func TestMiTubeKeepsItsPriority(t *testing.T) {
	for range 20 {
		cmd := exec.Command("true")
		if err := Start(cmd); err != nil {
			t.Fatal(err)
		}
		cmd.Wait()
		Run(func() {})
	}
	for range 20 {
		cmd := exec.Command("sleep", "5")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		got := niceOf(t, cmd.Process.Pid)
		cmd.Process.Kill()
		cmd.Wait()
		if got != 0 {
			t.Fatalf("a process MiTube started the usual way has nice %d", got)
		}
	}
}

// niceOf reads field 19 of /proc/<pid>/stat; the name before it, in
// brackets, may hold spaces.
func niceOf(t *testing.T, pid int) int {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		t.Fatal(err)
	}
	return niceIn(b)
}

func niceIn(stat []byte) int {
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+2:]))
	n, _ := strconv.Atoi(fields[16])
	return n
}
