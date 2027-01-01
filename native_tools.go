//go:build !controlplane

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

type apiCall struct {
	ID       string `json:"id"`
	Index    int    `json:"index,omitempty"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

func (c *apiCall) merge(fragment apiCall) error {
	if fragment.Index != 0 || len(fragment.ID)+len(c.ID) > 256 || len(fragment.Function.Arguments)+len(c.Function.Arguments) > 16384 || len(fragment.Function.Name)+len(c.Function.Name) > 64 {
		return errors.New("expected one bounded tool call")
	}
	c.ID += fragment.ID
	c.Type = "function"
	c.Function.Name += fragment.Function.Name
	c.Function.Arguments += fragment.Function.Arguments
	return nil
}
func apiTool(files []string) any {
	return map[string]any{"type": "function", "function": map[string]any{
		"name": "read_file", "description": "Ask the operator to share a text file from the selected workspace.",
		"parameters": map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string", "enum": files}}, "required": []string{"name"}, "additionalProperties": false},
	}}
}

var apiFilePattern = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,127}$`)

func apiFilename(name string) bool {
	return filepath.IsLocal(name) && filepath.Base(name) == name && !strings.HasPrefix(name, ".") && apiFilePattern.MatchString(name)
}
func (t apiTurn) readFile(call apiCall, approve func(io.Reader) bool) (string, error) {
	var args struct{ Name string }
	if call.ID == "" || call.Function.Name != "read_file" || json.Unmarshal([]byte(call.Function.Arguments), &args) != nil || !apiFilename(args.Name) || !slices.Contains(t.Config.Files, args.Name) {
		return "", errors.New("unsupported workspace tool or file")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", errors.New("no workspace")
	}
	details, _ := json.Marshal(map[string]string{"file": args.Name, "send_to": t.Config.Endpoint, "model": t.Config.Model})
	req, _ := json.Marshal(hookRequest{Event: "PermissionRequest", Tool: "ShareFile", Input: details, CWD: cwd})
	if !approve(bytes.NewReader(req)) {
		return "", errors.New("file sharing was not approved")
	}
	// Only direct children of the pinned working directory. Never follow links.
	return readLocalText(args.Name)
}
func readLocalText(name string) (string, error) {
	f, err := os.OpenFile(name, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return "", errors.New("cannot open approved file")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return "", errors.New("expected a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, 16385))
	if err != nil || len(data) > 16384 || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", errors.New("expected UTF-8 text up to 16 KiB")
	}
	return string(data), nil
}
