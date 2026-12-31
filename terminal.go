//go:build !controlplane && (darwin || linux)

package main

import (
	"golang.org/x/sys/unix"
	"os"
	"os/exec"
	"syscall"
)

func terminal(cmd *exec.Cmd) (*os.File, error) {
	master, slave, err := openTerminal()
	if err != nil {
		return nil, err
	}
	defer slave.Close()
	if cmd.Stdin == nil {
		cmd.Stdin = slave
	}
	cmd.Stdout = slave
	cmd.Stderr = slave
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
	cmd.SysProcAttr.Setctty = true
	cmd.SysProcAttr.Ctty = 1 // stdout remains the PTY when structured input uses a pipe
	if err := cmd.Start(); err != nil {
		master.Close()
		return nil, err
	}
	return master, nil
}

func setColumns(tty *os.File, columns int) error {
	raw, err := tty.SyscallConn()
	if err != nil {
		return err
	}
	var resizeErr error
	if err := raw.Control(func(fd uintptr) {
		resizeErr = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &unix.Winsize{Col: uint16(columns), Row: 30})
	}); err != nil {
		return err
	}
	return resizeErr
}
