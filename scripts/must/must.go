// Package must is for the scripts: a failure ends them with its message.
package must

import (
	"log"
	"os"
	"os/exec"
)

func Ok(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func Get[T any](v T, err error) T {
	Ok(err)
	return v
}

func Get2[A, B any](a A, b B, err error) (A, B) {
	Ok(err)
	return a, b
}

// Run shows the command's errors as they happen.
func Run(name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Stderr = os.Stderr
	Ok(cmd.Run())
}
