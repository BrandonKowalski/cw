package cli

import (
	"io"
	"os"
	"os/signal"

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
	if !foreground(fd) {
		return func() {}
	}
	held := *old
	held.Lflag &^= unix.ECHO | unix.ECHONL
	held.Lflag |= unix.NOFLSH
	if err := unix.IoctlSetTermios(fd, unix.TIOCSETA, &held); err != nil {
		return func() {}
	}
	restore := func() {
		if foreground(fd) {
			unix.IoctlSetTermios(fd, unix.TIOCSETA, old)
		}
	}
	killed := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(killed, unix.SIGTERM, unix.SIGHUP, unix.SIGQUIT)
	go func() {
		select {
		case s := <-killed:
			restore()
			signal.Reset(s)
			unix.Kill(os.Getpid(), s.(unix.Signal))
		case <-done:
		}
	}()
	return func() {
		signal.Stop(killed)
		close(done)
		restore()
	}
}

func foreground(fd int) bool {
	pgrp, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)
	return err == nil && pgrp == unix.Getpgrp()
}
