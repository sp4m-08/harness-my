//go:build !windows

package sandbox

import "os/exec"

func hideConsoleWindow(_ *exec.Cmd) {}
