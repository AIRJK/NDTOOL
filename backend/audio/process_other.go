//go:build !windows

package audio

import "os/exec"

func hide(cmd *exec.Cmd) {}
