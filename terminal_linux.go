//go:build !controlplane

package main

import (
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// Linux devpts creates a slave when /dev/ptmx is opened. Unlock it and
// open both ends without acquiring a controlling terminal in the parent.
func openTerminal() (*os.File, *os.File, error) {
	const flags = os.O_RDWR | unix.O_NOCTTY
	master, err := os.OpenFile("/dev/ptmx", flags, 0)
	if err != nil {
		return nil, nil, err
	}
	fail := func(err error) (*os.File, *os.File, error) { master.Close(); return nil, nil, err }
	fd := int(master.Fd())
	if err = unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		return fail(err)
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		return fail(err)
	}
	if err = setColumns(master, 100); err != nil {
		return fail(err)
	}
	slave, err := os.OpenFile("/dev/pts/"+strconv.Itoa(n), flags, 0)
	if err != nil {
		return fail(err)
	}
	return master, slave, nil
}
