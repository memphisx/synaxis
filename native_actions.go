//go:build !controlplane

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func (c apiProfile) hasTools() bool { return len(c.Files)+len(c.EditFiles)+len(c.Tests) > 0 }
func (c apiProfile) validActions() bool {
	if len(c.EditFiles) > 16 || len(c.Tests) > 12 {
		return false
	}
	for _, name := range c.EditFiles {
		if !apiFilename(name) || !visibleFile(name) {
			return false
		}
	}
	for name, args := range c.Tests {
		if !valid.MatchString(name) || len(args) == 0 || len(args) > 32 || !filepath.IsAbs(args[0]) {
			return false
		}
		for _, arg := range args {
			if len(arg) > 512 || strings.ContainsAny(arg, "\x00\r\n") {
				return false
			}
		}
	}
	return true
}
func (c apiProfile) availableTools() []any {
	var tools []any
	if len(c.Files) > 0 {
		tools = append(tools, apiTool(c.Files))
	}
	add := func(name, desc string, names []string, fields ...string) {
		if len(names) == 0 {
			return
		}
		props := map[string]any{"name": rpcMap{"type": "string", "enum": names}}
		for _, field := range fields {
			props[field] = rpcMap{"type": "string"}
		}
		tools = append(tools, rpcMap{"type": "function", "function": rpcMap{"name": name, "description": desc, "parameters": rpcMap{"type": "object", "properties": props, "required": append([]string{"name"}, fields...), "additionalProperties": false}}})
	}
	add("edit_file", "Propose replacing one exact unique text fragment in an existing file. Requires operator approval.", c.EditFiles, "before", "after")
	add("run_test", "Request one locally configured test suite. Only pass or failure is returned.", slices.Sorted(maps.Keys(c.Tests)))
	return tools
}
func (t apiTurn) perform(call apiCall, approve func(io.Reader) bool) (string, string, error) {
	if call.Function.Name == "read_file" {
		text, err := t.readFile(call, approve)
		return text, "Shared approved workspace file", err
	}
	var args struct {
		Name          string
		Before, After *string
	}
	raw := call.Function.Arguments
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	invalid := errors.New("invalid or unavailable workspace action")
	if call.ID == "" || !t.Config.validActions() || !json.Valid([]byte(raw)) || dec.Decode(&args) != nil {
		return "", "", invalid
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", invalid
	}
	allow := func(tool string, details any) bool {
		data, err := json.Marshal(details)
		if err != nil {
			return false
		}
		req, err := json.Marshal(hookRequest{Event: "PermissionRequest", Tool: tool, Input: data, CWD: cwd})
		return err == nil && len(req) <= permissionLimit && approve(bytes.NewReader(req))
	}
	switch call.Function.Name {
	case "edit_file":
		if !slices.Contains(t.Config.EditFiles, args.Name) || args.Before == nil || args.After == nil || *args.Before == "" || *args.Before == *args.After || strings.ContainsRune(*args.After, 0) {
			return "", "", invalid
		}
		current, err := readLocalText(args.Name)
		if err != nil || strings.Count(current, *args.Before) != 1 {
			return "", "", errors.New("edit requires an exact unique match in an editable text file")
		}
		next := strings.Replace(current, *args.Before, *args.After, 1)
		if len(next) > 16384 {
			return "", "", errors.New("edited file exceeds 16 KiB")
		}
		if !allow("EditFile", rpcMap{"file": args.Name, "before": current, "after": next}) {
			return "", "", errors.New("edit declined, expired or too large to review")
		}
		dir, err := os.Open(".")
		if err != nil {
			return "", "", invalid
		}
		defer dir.Close()
		if !replaceReviewed(int(dir.Fd()), args.Name, []byte(current), []byte(next)) {
			return "", "", errors.New("file changed or cannot be replaced safely")
		}
		return "Edit applied", "Edited " + args.Name, nil
	case "run_test":
		argv := t.Config.Tests[args.Name]
		if len(argv) == 0 || args.Before != nil || args.After != nil {
			return "", "", invalid
		}
		if !allow("RunTest", rpcMap{"suite": args.Name, "argv": argv}) {
			return "", "", errors.New("test run not approved")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "CI=1"}
		result := "passed"
		if err := cmd.Run(); err != nil {
			result = "failed"
			if ctx.Err() != nil {
				result = "timed out"
			} else if cmd.ProcessState == nil {
				return "", "", errors.New("configured test executable unavailable")
			}
		}
		return result, "Test " + args.Name + " " + result, nil
	}
	return "", "", invalid
}
