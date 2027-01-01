package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

const imageCommandLimit = (1280 + 16) << 10

func imageUpload(r *http.Request) bool {
	return r.Method == "POST" && r.URL.Path == "/api" && r.Header.Get("X-Synaxis-Image") == "1"
}

func decodeCommand(w http.ResponseWriter, r *http.Request, c *Command) bool {
	if r.Method != "POST" {
		return false
	}
	limit := int64(16384)
	if imageUpload(r) {
		limit = imageCommandLimit
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil || json.Unmarshal(data, c) != nil {
		return false
	}
	if !c.hasMedia() {
		return !imageUpload(r)
	}
	size := len(data) - len(c.Image)
	for _, a := range c.Attachments {
		size -= len(a.Data)
	}
	return imageUpload(r) && size <= 16384 && c.validImage()
}

func (c Command) validImage() bool {
	if !c.hasMedia() {
		return true
	}
	if c.Action != "start" || c.TaskID != "" || (c.Parent == "" && !c.supportsMedia(c.Tool, c.OneShot)) {
		return false
	}
	if len(c.Attachments) > 8 || c.Image != "" && !validPicture(c.Image) {
		return false
	}
	size := len(c.Image)
	for _, a := range c.Attachments {
		size += len(a.Data)
		if size > 1280<<10 || a.Name == "" || len(a.Name) > 255 || strings.ContainsAny(a.Name, "\\/\x00\n\r") || a.Data == "" {
			return false
		}
		switch a.Kind {
		case "image":
			if !validPicture(a.Data) {
				return false
			}
		case "text", "pdf":
			b, err := base64.StdEncoding.Strict().DecodeString(a.Data)
			if err != nil {
				return false
			}
			if a.Kind == "text" && (!utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0) {
				return false
			}
			if a.Kind == "pdf" && ((c.Tool != "" && c.Tool != "Claude Code") || !bytes.HasPrefix(b, []byte("%PDF-"))) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

type chatAttachment struct{ Name, Kind, Data string }

func (c Command) hasMedia() bool { return c.Image != "" || len(c.Attachments) > 0 }
func (c Command) media() []chatAttachment {
	if c.Image == "" {
		return c.Attachments
	}
	return append([]chatAttachment{{Kind: "image", Data: c.Image}}, c.Attachments...)
}
func (a chatAttachment) text() string {
	data, _ := base64.StdEncoding.DecodeString(a.Data)
	return "Attached file: " + a.Name + "\n" + string(data)
}
func validPicture(value string) bool {
	kind, data, ok := strings.Cut(value, ",")
	if !ok || len(data) > 512<<10 || (kind != "data:image/jpeg;base64" && kind != "data:image/png;base64") {
		return false
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(data)
	if err != nil {
		return false
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	return err == nil && kind == "data:image/"+format+";base64" && config.Width > 0 && config.Height > 0 && config.Width <= 4096 && config.Height <= 4096
}

func (c Command) supportsMedia(tool string, opts *runOptions) bool {
	if opts == nil {
		return false
	}
	if tool == "Claude Code" {
		return !opts.Native
	}
	if tool == "Codex" && opts.Native {
		return true
	}
	if tool != "Codex" && tool != "Synaxis" && !(tool == "Hermes" && opts.ACP) {
		return false
	}
	if c.Image != "" {
		return false
	}
	for _, a := range c.Attachments {
		if a.Kind != "text" {
			return false
		}
	}
	return true
}
func (c Command) textInput() string {
	if len(c.Attachments) == 0 {
		return c.Input
	}
	var body strings.Builder
	body.WriteString(c.Input)
	for _, file := range c.Attachments {
		if file.Kind == "text" {
			body.WriteString("\n\n")
			body.WriteString(file.text())
		}
	}
	return body.String()
}
