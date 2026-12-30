//go:build !controlplane

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceListing(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{".hidden", "alpha team/.git", "beta"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "other")); err != nil {
		t.Fatal(err)
	}
	page := workspaceListing(root, "", "first")
	if page.Request != "first" || len(page.Dirs) != 2 || page.Dirs[0].Name != "alpha team" || !page.Dirs[0].Git || page.Dirs[1].Git {
		t.Fatal(page)
	}
	for _, path := range []string{"/", "..", "alpha team/..", "other", ".hidden", "alpha team/.git", "missing"} {
		if page := workspaceListing(root, path, "bad"); page.Error == "" || page.Path != "" || len(page.Dirs) != 0 {
			t.Fatal(page)
		}
	}
	if page := workspaceListing(root, "beta", "next"); page.Error != "" || page.Path != filepath.Join(root, "beta") {
		t.Fatal(page)
	}
	for i := 0; i < 135; i++ {
		if err := os.Mkdir(filepath.Join(root, fmt.Sprint(i)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if page := workspaceListing(root, "", "limit"); !page.Partial || len(page.Dirs) != 128 {
		t.Fatal(page)
	}
}
