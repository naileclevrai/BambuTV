package video

import (
	"os/exec"
	"runtime"
	"syscall"
)

// runTied garantit que go2rtc s'arrête avec l'application, même tuée.
func runTied(cmd *exec.Cmd) error {
	runtime.LockOSThread() // Pdeathsig est lié au thread qui crée le processus
	defer runtime.UnlockOSThread()
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	return cmd.Run()
}
