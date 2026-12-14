package main_test

import (
	"bytes"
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
	if err := ioctls(ptm,
		ioctl{syscall.TIOCPTYGRANT, 0},
		ioctl{syscall.TIOCPTYUNLK, 0},
		ioctl{syscall.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0]))},
	); err != nil {
		return nil, "", err
	}
	return ptm, string(name[:bytes.IndexByte(name[:], 0)]), nil
}
