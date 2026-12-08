//go:build !windows
// +build !windows

package utils

import (
	"os/exec"
	"syscall"
)

func HideWindow(command *exec.Cmd) {}

func Detach(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
