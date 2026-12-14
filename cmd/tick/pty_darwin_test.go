package main_test

import (
	"bytes"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// openPTY opens a pseudo-terminal, returning its controlling side and the
// path of the terminal a process writes to.
func openPTY() (*os.File, string, error) {
	ptm, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, "", err
	}
	var name [128]byte
	for _, req := range []struct {
		op  uintptr
		arg uintptr
	}{
		{syscall.TIOCPTYGRANT, 0},
		{syscall.TIOCPTYUNLK, 0},
		{syscall.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0]))},
	} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, ptm.Fd(), req.op, req.arg); errno != 0 {
			_ = ptm.Close()
			return nil, "", fmt.Errorf("ioctl %#x on /dev/ptmx: %w", req.op, errno)
		}
	}
	return ptm, string(name[:bytes.IndexByte(name[:], 0)]), nil
}
