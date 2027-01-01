package main

import (
	"log"
	"net/http"
)

// Fixed vocabulary only. Provider text, terminal data and arguments must not
// enter durable history or the control plane log through these fields.
type sessionDiagnostic struct {
	Stage  string
	Reason string `json:",omitempty"`
	HTTP   int    `json:",omitempty"`
}

func (d sessionDiagnostic) safe() sessionDiagnostic {
	switch d.Stage {
	case "validation", "limits", "workspace", "profile", "options", "process", "initialize", "thread", "turn-start", "turn", "provider", "adapter":
	default:
		return sessionDiagnostic{}
	}
	switch d.Reason {
	case "dns", "tls", "refused", "timeout", "stream", "missing", "denied", "unavailable", "not-repo", "keychain":
	default:
		d.Reason = ""
	}
	if d.HTTP < 400 || d.HTTP > 599 {
		d.HTTP = 0
	}
	return d
}

func logTransition(client string, prev, r record) {
	if prev.Status == r.Status && prev.ProviderIssue == r.ProviderIssue && prev.Diagnostic == r.Diagnostic {
		return
	}
	d := r.Diagnostic.safe()
	issue := ""
	if knownIssue(r.ProviderIssue) {
		issue = r.ProviderIssue
	}
	log.Printf("session client=%q id=%q tool=%q profile=%q status=%q issue=%q stage=%q reason=%q http=%d", client, r.ID, r.Tool, r.Profile, r.Status, issue, d.Stage, d.Reason, d.HTTP)
}

type launchResponse struct {
	http.ResponseWriter
	command *Command
}

func (w launchResponse) WriteHeader(status int) {
	if status >= 400 {
		c := w.command
		log.Printf("launch rejected client=%.48q tool=%.24q profile=%.48q http=%d", c.Node, c.Tool, c.Profile, status)
	}
	w.ResponseWriter.WriteHeader(status)
}
