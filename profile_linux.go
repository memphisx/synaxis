//go:build !controlplane

package main

import "golang.org/x/sys/unix"

func moveProfile(dir int, from, to string) error {
	return unix.Renameat2(dir, from, dir, to, unix.RENAME_NOREPLACE)
}
