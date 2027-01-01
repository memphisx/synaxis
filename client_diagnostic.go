//go:build !controlplane

package main

import (
	"strconv"
	"strings"
)

func diagnose(stage, text string) sessionDiagnostic {
	text = strings.ToLower(text)
	d := sessionDiagnostic{Stage: stage}
	if m := providerHTTP.FindStringSubmatch(text); len(m) > 1 {
		d.HTTP, _ = strconv.Atoi(m[1])
	}
	switch {
	case containsIssue(text, "not inside a trusted directory", "not a git repository", "skip-git-repo-check"):
		d.Reason = "not-repo"
	case containsIssue(text, "keychain", "couldn't save your login"):
		d.Reason = "keychain"
	case containsIssue(text, "no such host", "dns error", "failed to lookup address", "name resolution"):
		d.Reason = "dns"
	case containsIssue(text, "certificate verify failed", "invalid peer certificate", "unknownissuer", "tls handshake", "certificate signed by unknown authority"):
		d.Reason = "tls"
	case containsIssue(text, "connection refused"):
		d.Reason = "refused"
	case containsIssue(text, "timed out", "timeout", "deadline exceeded"):
		d.Reason = "timeout"
	case containsIssue(text, "streamdisconnected", "stream disconnected", "response_stream_disconnected"):
		d.Reason = "stream"
	case containsIssue(text, "permission denied", "operation not permitted"):
		d.Reason = "denied"
	case containsIssue(text, "executable file not found", "no such file", "missing or inaccessible"):
		d.Reason = "missing"
	case containsIssue(text, "unavailable", "inaccessible", "missing or changed"):
		d.Reason = "unavailable"
	}
	return d.safe()
}
