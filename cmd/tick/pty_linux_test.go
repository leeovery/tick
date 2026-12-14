package main_test

import (
	"fmt"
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
	for _, req := range []struct {
		op  uintptr
		arg uintptr
	}{
		{syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))},
		{syscall.TIOCGPTN, uintptr(unsafe.Pointer(&n))},
	} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, ptm.Fd(), req.op, req.arg); errno != 0 {
			_ = ptm.Close()
			return nil, "", fmt.Errorf("ioctl %#x on /dev/ptmx: %w", req.op, errno)
		}
	}
	return ptm, "/dev/pts/" + strconv.FormatUint(uint64(n), 10), nil
}
