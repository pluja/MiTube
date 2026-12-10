//go:build !linux

package lowpriority

import "os/exec"

// Start is cmd.Start: MiTube's image runs on Linux, where jobs are lowered.
func Start(cmd *exec.Cmd) error { return cmd.Start() }

func Run(fn func()) { fn() }
