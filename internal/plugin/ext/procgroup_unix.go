//go:build unix

package ext

import (
	"os/exec"
	"syscall"
)

// processGroup 让插件进程成为新进程组的组长：结束插件时对整个组发 SIGKILL，
// 插件派生的子孙进程（继承进程组）一并结束，不会成为孤儿继续占用管道与资源。
type processGroup struct{ pgid int }

func prepareProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

func attachProcessGroup(cmd *exec.Cmd) (*processGroup, error) {
	return &processGroup{pgid: cmd.Process.Pid}, nil
}

// kill 结束整个进程组。组长已被回收时，只要组内还有进程，该组号就不会被复用（POSIX）。
func (g *processGroup) kill() {
	if g == nil || g.pgid <= 0 {
		return
	}
	_ = syscall.Kill(-g.pgid, syscall.SIGKILL)
}

func (g *processGroup) release() {}
