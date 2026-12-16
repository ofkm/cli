//go:build darwin || freebsd || netbsd || openbsd

package cli

import (
	"bufio"
	"io"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

func readSecretFromFile(f *os.File) (string, bool, error) {
	fd := f.Fd()
	var oldState syscall.Termios
	if _, _, errno := syscall.Syscall6(
		syscall.SYS_IOCTL,
		fd,
		uintptr(syscall.TIOCGETA),
		uintptr(unsafe.Pointer(&oldState)),
		0, 0, 0,
	); errno != 0 {
		return "", false, nil
	}

	newState := oldState
	newState.Lflag &^= syscall.ECHO
	if _, _, errno := syscall.Syscall6(
		syscall.SYS_IOCTL,
		fd,
		uintptr(syscall.TIOCSETA),
		uintptr(unsafe.Pointer(&newState)),
		0, 0, 0,
	); errno != 0 {
		return "", false, nil
	}
	defer func() {
		_, _, _ = syscall.Syscall6(
			syscall.SYS_IOCTL,
			fd,
			uintptr(syscall.TIOCSETA),
			uintptr(unsafe.Pointer(&oldState)),
			0, 0, 0,
		)
	}()

	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", true, err
	}
	if err == io.EOF && line == "" {
		return "", true, io.EOF
	}
	return strings.TrimRight(line, "\r\n"), true, nil
}
