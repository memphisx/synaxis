//go:build !controlplane && (darwin || linux)

package main

/*
#include <stddef.h>
#ifdef __APPLE__
#include <util.h>
#else
#include <pty.h>
#endif
static int terminal(int *m,int *s){
 struct winsize size={30,100,0,0};
 return openpty(m,s,NULL,NULL,&size);
}
*/
import "C"
import (
	"os"
	"os/exec"
	"syscall"
)

func terminal(cmd *exec.Cmd) (*os.File, error) {
	var m, s C.int
	syscall.ForkLock.Lock()
	result, err := C.terminal(&m, &s)
	if result != 0 {
		syscall.ForkLock.Unlock()
		return nil, err
	}
	syscall.CloseOnExec(int(m))
	syscall.CloseOnExec(int(s))
	syscall.ForkLock.Unlock()
	master, slave := os.NewFile(uintptr(m), "master"), os.NewFile(uintptr(s), "slave")
	defer slave.Close()
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
	cmd.SysProcAttr.Setctty = true
	if err := cmd.Start(); err != nil {
		master.Close()
		return nil, err
	}
	return master, nil
}
