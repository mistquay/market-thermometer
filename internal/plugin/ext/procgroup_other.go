//go:build !unix && !windows

package ext

import "os/exec"

// 其他平台不支持进程组：只结束插件进程本身。
type processGroup struct{}

func prepareProcessGroup(*exec.Cmd) {}

func attachProcessGroup(*exec.Cmd) (*processGroup, error) { return nil, nil }

func (g *processGroup) kill() {}

func (g *processGroup) release() {}
