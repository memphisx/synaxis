//go:build !controlplane

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

var scanMarkers = map[string]string{".claude": "Claude Code", ".codex": "Codex", ".hermes": "Hermes"}

func shortLine(text string, max int) string {
	text = strings.Join(strings.Fields(strings.ToValidUTF8(text, "")), " ")
	if len(text) <= max {
		return text
	}
	for !utf8.RuneStart(text[max]) {
		max--
	}
	return text[:max]
}

func readmeSummary(dir string) string {
	for _, file := range []string{"README.md", "README", "README.txt", "readme.md"} {
		path := filepath.Join(dir, file)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, 8192))
		f.Close()
		if err != nil || !utf8.Valid(data) || bytes.ContainsRune(data, 0) {
			continue
		}
		lines := strings.Split(string(data), "\n")
		front := false
		for i, line := range lines {
			line = strings.TrimSpace(line)
			if line == "---" && (front || i == 0) {
				front = !front
				continue
			}
			if front || line == "" || strings.ContainsAny(line[:1], "#[<!>|*-=") {
				continue
			}
			if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
				break
			}
			if len(line) < 12 || strings.Contains(line, "://") || strings.Contains(line, "=") {
				continue
			}
			return shortLine(line, 280)
		}
	}
	return ""
}

func localMetadata(path string) *folderMetadata {
	m := &folderMetadata{Summary: readmeSummary(path)}
	info, err := os.Lstat(filepath.Join(path, ".git"))
	if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
		return m
	}
	dir, err := os.Open(path)
	if err != nil {
		return m
	}
	defer dir.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if branch, _, err := gitCommand(ctx, dir, 512, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		m.Branch = shortLine(branch, 120)
	}
	if log, _, err := gitCommand(ctx, dir, 1024, "log", "-1", "--format=%h%n%s", "--no-decorate"); err == nil {
		hash, subject, _ := strings.Cut(log, "\n")
		m.Commit = shortLine(hash, 64)
		m.Subject = shortLine(subject, 180)
	}
	return m
}

func discoverProjects(path string, recursive, metadata bool) ([]scanMatch, error) {
	root, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	var matches []scanMatch
	var visit func(string) error
	visit = func(dir string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		m := scanMatch{Path: dir}
		for _, entry := range entries {
			if t := scanMarkers[entry.Name()]; t != "" && entry.IsDir() {
				m.Tools = append(m.Tools, t)
			}
		}
		if len(m.Tools) > 0 {
			if len(matches) >= projectLimit {
				return fmt.Errorf("more than %d projects found, scan a smaller folder", projectLimit)
			}
			if _, ok := m.project("scan"); !ok || !utf8.ValidString(dir) {
				return fmt.Errorf("invalid project name or path %q", dir)
			}
			if metadata {
				m.Metadata = localMetadata(dir)
			}
			matches = append(matches, m)
		}
		if recursive {
			for _, entry := range entries {
				name := entry.Name()
				if !entry.IsDir() || scanMarkers[name] != "" || name == ".git" || name == ".synaxis" || name == "node_modules" || name == "vendor" || name == ".venv" {
					continue
				}
				if err := visit(filepath.Join(dir, name)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := visit(root); err != nil {
		return nil, err
	}
	return matches, nil
}

func scanCommand(args []string, out io.Writer) error {
	f := flag.NewFlagSet("scan", flag.ContinueOnError)
	f.Usage = func() {
		fmt.Fprintln(f.Output(), "Usage: synaxis scan -client NAME -server URL [-recursive] [-dry-run] [-no-metadata] DIRECTORY")
		f.PrintDefaults()
	}
	name := f.String("client", "", "registered client name")
	server := f.String("server", "http://127.0.0.1:8080", "control plane")
	recursive := f.Bool("recursive", false, "include nested projects")
	dry := f.Bool("dry-run", false, "preview locally without contacting the control plane")
	minimal := f.Bool("no-metadata", false, "omit README and Git details")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 1 || f.Arg(0) == "" || (!*dry && !valid.MatchString(*name)) {
		f.Usage()
		return errors.New("provide a client and one directory")
	}
	matches, err := discoverProjects(f.Arg(0), *recursive, !*minimal)
	if err != nil {
		return err
	}
	for _, m := range matches {
		fmt.Fprintf(out, "%q · %s\n", m.Path, strings.Join(m.Tools, ", "))
		if *dry && m.Metadata != nil {
			fmt.Fprintf(out, "  README %q · Git %q %q %q\n", m.Metadata.Summary, m.Metadata.Branch, m.Metadata.Commit, m.Metadata.Subject)
		}
	}
	if *dry || len(matches) == 0 {
		fmt.Fprintf(out, "%d projects found, nothing sent\n", len(matches))
		return nil
	}
	base := strings.TrimRight(*server, "/")
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Path != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("provide the client's HTTP(S) control plane address")
	}
	key, err := setting("SYNAXIS_KEY")
	if err != nil {
		return err
	}
	if key == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		data, err := privateFile(pairedFile(home, *name, base))
		if err != nil {
			return fmt.Errorf("cannot read pairing for %s, check the client name and server address or pair first: %w", *name, err)
		}
		key = strings.TrimSpace(string(data))
	}
	if len(key) < 24 {
		return errors.New("invalid client credential")
	}
	body, err := json.Marshal(matches)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("POST", base+"/projects/scan/"+*name, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	c := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401:
		return errors.New("client registration rejected, check the server address and pairing")
	case 409:
		return fmt.Errorf("import would exceed the %d project limit, nothing added", projectLimit)
	case 200:
	default:
		return fmt.Errorf("project scan returned HTTP %d", res.StatusCode)
	}
	var result scanResult
	if err := json.NewDecoder(io.LimitReader(res.Body, 2048)).Decode(&result); err != nil || result.Added+result.Existing+result.Updated != len(matches) {
		return errors.New("unexpected scan response, check the control plane version")
	}
	fmt.Fprintf(out, "%d added, %d refreshed, %d unchanged. Open Projects in Synaxis.\n", result.Added, result.Updated, result.Existing)
	return nil
}
