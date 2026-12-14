//go:build darwin || linux

package main_test

import (
	"fmt"
	"os"
	"syscall"
)

// ioctl is one request on a pseudo-terminal's controlling side.
type ioctl struct {
	op, arg uintptr
}

// ioctls makes each request on ptm in turn, closing it at the first that
// fails.
func ioctls(ptm *os.File, reqs ...ioctl) error {
	for _, req := range reqs {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, ptm.Fd(), req.op, req.arg); errno != 0 {
			_ = ptm.Close()
			return fmt.Errorf("ioctl %#x on /dev/ptmx: %w", req.op, errno)
		}
	}
	return nil
}
