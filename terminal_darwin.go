//go:build !controlplane && darwin

package main

/*
#include <stddef.h>
#include <util.h>
static int terminal(int *m,int *s){
 struct winsize size={30,100,0,0};
 return openpty(m,s,NULL,NULL,&size);
}
*/
import "C"
import (
	"os"
	"syscall"
)

func openTerminal() (*os.File, *os.File, error) {
	var m, s C.int
	syscall.ForkLock.Lock()
	result, err := C.terminal(&m, &s)
	if result != 0 {
		syscall.ForkLock.Unlock()
		return nil, nil, err
	}
	syscall.CloseOnExec(int(m))
	syscall.CloseOnExec(int(s))
	syscall.ForkLock.Unlock()
	return os.NewFile(uintptr(m), "master"), os.NewFile(uintptr(s), "slave"), nil
}
