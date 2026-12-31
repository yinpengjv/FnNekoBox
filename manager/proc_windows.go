//go:build windows

package main

import (
	"os/exec"
)

func setProcAttr(cmd *exec.Cmd) {}

func terminateProc(cmd *exec.Cmd) error {
	return cmd.Process.Kill()
}

func readMem(pid int) int64 { return 0 }
