//go:build !controlplane

package main

import "golang.org/x/sys/unix"

func swapVersion(dir int, a, b string) error {
	return unix.RenameatxNp(dir, a, dir, b, unix.RENAME_SWAP)
}
