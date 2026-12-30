//go:build !linux && !windows

package video

import "os/exec"

func runTied(cmd *exec.Cmd) error { return cmd.Run() }
