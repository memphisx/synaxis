//go:build !controlplane

package main

import (
	"bytes"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// Browser requests only identify versions that the same worker previously
// read from this exact workspace path. Never accept replacement bytes.
type fileVersion struct {
	token, base, path string
	data              []byte
	expiry            time.Time
}

func (a *agent) canRestoreFiles() bool {
	return a.canInspectFiles() && os.Getenv("SYNAXIS_CHAT_RESTORE") == "1"
}
func (a *agent) rememberVersion(base, path string, data []byte) string {
	v := fileVersion{rand.Text(), base, path, data, time.Now().Add(time.Hour)}
	if len(a.versions) >= 32 {
		a.versions[0] = fileVersion{}
		a.versions = a.versions[1:]
	}
	a.versions = append(a.versions, v)
	return v.token
}
func (a *agent) restoreFile(base string, c Command) bool {
	if !a.canRestoreFiles() || c.Input == "" || !visibleFile(c.Input) || !workspaceAllowed(a.workspaceRoot, base) || base == "" || c.Version == c.Expected {
		return false
	}
	var want, old *fileVersion
	for i := range a.versions {
		v := &a.versions[i]
		if v.base != base || v.path != c.Input || time.Now().After(v.expiry) {
			continue
		}
		if v.token == c.Version {
			want = v
		}
		if v.token == c.Expected {
			old = v
		}
	}
	if want == nil || old == nil {
		return false
	}
	replacement := want.data
	if c.Operation == "restore-hunk" {
		var ok bool
		replacement, ok = restoreHunk(want.data, old.data, c.Hunk)
		if !ok {
			return false
		}
	}
	dir, err := openLaunchDir(a.launchRoot, a.workspaceRoot, filepath.Dir(filepath.Join(base, c.Input)))
	if err != nil {
		return false
	}
	defer dir.Close()
	return replaceReviewed(int(dir.Fd()), filepath.Base(c.Input), old.data, replacement)
}
func replaceReviewed(d int, name string, expected, replacement []byte) bool {
	read := func(path string) (os.FileInfo, bool) {
		fd, err := unix.Openat(d, path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NONBLOCK|unix.O_NOFOLLOW, 0)
		if err != nil {
			return nil, false
		}
		f := os.NewFile(uintptr(fd), path)
		defer f.Close()
		var stat unix.Stat_t
		if unix.Fstat(fd, &stat) != nil || stat.Nlink != 1 || int(stat.Uid) != os.Geteuid() || stat.Mode&0200 == 0 {
			return nil, false
		}
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(expected)) {
			return nil, false
		}
		data, err := io.ReadAll(io.LimitReader(f, chatBlock+1))
		return info, err == nil && bytes.Equal(data, expected)
	}
	info, ok := read(name)
	if !ok {
		return false
	}
	tmp := ".synaxis-restore-" + rand.Text()
	fd, err := unix.Openat(d, tmp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return false
	}
	cleanup := true
	defer func() {
		if cleanup {
			unix.Unlinkat(d, tmp, 0)
		}
	}()
	f := os.NewFile(uintptr(fd), tmp)
	_, err = f.Write(replacement)
	if err == nil {
		err = f.Chmod(info.Mode().Perm())
	}
	if err == nil {
		err = f.Sync()
	}
	if f.Close() != nil || err != nil {
		return false
	}
	check, ok := read(name)
	if !ok || !os.SameFile(info, check) || swapVersion(d, name, tmp) != nil {
		return false
	}
	// The swap keeps the replaced inode until we verify the precondition.
	prior, ok := read(tmp)
	if !ok || !os.SameFile(info, prior) {
		cleanup = swapVersion(d, name, tmp) == nil
		return false
	}
	return true
}

// A unified diff hunk identifies two line ranges. Splice only bytes from
// versions already retained for this file, preserving CRLF and final newlines.
func restoreHunk(saved, current []byte, h []int) ([]byte, bool) {
	if len(h) != 4 {
		return nil, false
	}
	span := func(data []byte, start, count int) (int, int, bool) {
		if count > 0 {
			if start < 1 {
				return 0, 0, false
			}
			start--
		}
		if count < 0 || start < 0 || start > len(data) || count > len(data) {
			return 0, 0, false
		}
		pos, first := 0, 0
		for i := 0; i < start+count; i++ {
			if pos >= len(data) {
				return 0, 0, false
			}
			if j := bytes.IndexByte(data[pos:], '\n'); j >= 0 {
				pos += j + 1
			} else {
				pos = len(data)
			}
			if i+1 == start {
				first = pos
			}
		}
		return first, pos, true
	}
	a, b, ok := span(saved, h[0], h[1])
	x, y, valid := span(current, h[2], h[3])
	if !ok || !valid || len(current)-(y-x)+(b-a) > chatBlock {
		return nil, false
	}
	result := bytes.Join([][]byte{current[:x], saved[a:b], current[y:]}, nil)
	return result, !bytes.Equal(result, current)
}
