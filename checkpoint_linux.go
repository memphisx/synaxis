//go:build !controlplane

package main

import "golang.org/x/sys/unix"

func swapVersion(dir int, a, b string) error {
	return unix.Renameat2(dir, a, dir, b, unix.RENAME_EXCHANGE)
}
