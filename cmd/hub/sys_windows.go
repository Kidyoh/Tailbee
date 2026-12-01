package main

import (
	"errors"
	"os"
	"os/exec"
)

func diskFree(string) (int64, bool) { return 0, false }

// execInto starts path with the same arguments and exits, since Windows can't replace a
// running process.
func execInto(path string) error {
	cmd := exec.Command(path, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	os.Exit(0)
	return errors.New("unreachable")
}
