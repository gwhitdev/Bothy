package main

import (
	"os"
	"syscall"
	"unsafe"
)

// terminal tells if a person can type on f. /dev/null is a character device,
// so the file mode alone is not enough.
func terminal(f *os.File) bool {
	var t syscall.Termios
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&t)))
	return e == 0
}
