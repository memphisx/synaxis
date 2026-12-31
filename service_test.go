//go:build !controlplane

package main

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClientService(t *testing.T) {
	s := clientService{platform: "linux", home: "/home/test user", exe: "/home/test user/synaxis", server: "https://control.example:8080", name: "desk", path: "/usr/bin:/bin", workspace: "/projects/A & B 100%"}
	t.Setenv("SYNAXIS_WORKSPACE_STRICT", "1")
	t.Setenv("SYNAXIS_WORKSPACE_GIT", "read")
	t.Setenv("SYNAXIS_KEY", "private-test-value")
	linux, err := s.render()
	if err != nil || !strings.Contains(linux, "-local=false") || !strings.Contains(linux, "SYNAXIS_WORKSPACE_STRICT=1") || !strings.Contains(linux, "SYNAXIS_WORKSPACE_GIT=read") || !strings.Contains(linux, `ExecStart=":/home/test user/synaxis"`) || !strings.Contains(linux, "100%%") || strings.Contains(linux, "private-test-value") || strings.Contains(linux, "-shell") {
		t.Fatal(linux, err)
	}
	s.platform = "darwin"
	s.shell = true
	s.local = true
	mac, err := s.render()
	var plist struct {
		XMLName xml.Name `xml:"plist"`
	}
	if err != nil || !strings.Contains(mac, "SYNAXIS_WORKSPACE_STRICT") || !strings.Contains(mac, "SYNAXIS_WORKSPACE_GIT") || xml.Unmarshal([]byte(mac), &plist) != nil || !strings.Contains(mac, "A &amp; B") || !strings.Contains(mac, "-local") || !strings.Contains(mac, "-shell") || strings.Contains(mac, "private-test-value") {
		t.Fatal(mac, err)
	}
	for _, v := range []string{"https://operator:secret@host", "http://host/?key=abc", "file:///path", "localhost"} {
		s.server = v
		if _, err := s.render(); err == nil {
			t.Fatal(v)
		}
	}
}
func TestClientServiceManager(t *testing.T) {
	for _, platform := range []string{"linux", "darwin"} {
		t.Run(platform, func(t *testing.T) {
			home := t.TempDir()
			s := clientService{platform: platform, home: home, exe: "/usr/bin/true", server: "http://localhost:8080", name: "desk", path: "/usr/bin"}
			t.Setenv("PATH", home)
			for _, bin := range []string{"systemctl", "launchctl"} {
				if err := os.WriteFile(filepath.Join(home, bin), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.manage("install"); err == nil {
				t.Fatal("missing key")
			}
			if err := os.Mkdir(filepath.Dir(s.keyFile()), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(s.keyFile(), []byte(strings.Repeat("x", 24)), 0600); err != nil {
				t.Fatal(err)
			}
			if err := s.manage("install"); err != nil {
				t.Fatal(err)
			}
			if err := s.manage("install"); err == nil {
				t.Fatal("overwrote service")
			}
			if err := s.manage("status"); err != nil {
				t.Fatal(err)
			}
			if err := s.manage("uninstall"); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(s.file()); !os.IsNotExist(err) {
				t.Fatal("service remained")
			}
			if _, err := os.Stat(s.keyFile()); err != nil {
				t.Fatal("key missing")
			}
		})
	}
}
