//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

func hidden(c *exec.Cmd) *exec.Cmd {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return c
}

// openFolder opens the download's folder in Explorer, with the file selected.
func openFolder(dir, file string) {
	if fileExists(file) {
		exec.Command("explorer", "/select,"+file).Start()
		return
	}
	exec.Command("explorer", dir).Start()
}

func openFile(p string) { hidden(exec.Command("cmd", "/c", "start", "", p)).Start() }
