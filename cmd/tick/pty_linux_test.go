package main_test

import (
	"os"
	"strconv"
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
	var unlock int32
	var n uint32
	if err := ioctls(ptm,
		ioctl{syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))},
		ioctl{syscall.TIOCGPTN, uintptr(unsafe.Pointer(&n))},
	); err != nil {
		return nil, "", err
	}
	return ptm, "/dev/pts/" + strconv.FormatUint(uint64(n), 10), nil
}
