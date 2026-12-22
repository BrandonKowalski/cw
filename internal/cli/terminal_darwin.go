package cli

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

func holdTerminal(w io.Writer) func() {
	f, ok := w.(*os.File)
	if !ok {
		return func() {}
	}
	fd := int(f.Fd())
	old, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		return func() {}
	}
	held := *old
	held.Lflag &^= unix.ECHO | unix.ECHONL
	held.Lflag |= unix.NOFLSH
	if err := unix.IoctlSetTermios(fd, unix.TIOCSETA, &held); err != nil {
		return func() {}
	}
	return func() { unix.IoctlSetTermios(fd, unix.TIOCSETA, old) }
}
