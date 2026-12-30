//go:build !windows

package main

import "os/exec"

func openFolder(dir, f string) { exec.Command("xdg-open", dir).Start() }
func openFile(p string)        { exec.Command("xdg-open", p).Start() }
func hidden(c *exec.Cmd) *exec.Cmd { return c }
