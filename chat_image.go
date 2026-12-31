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
)

const imageCommandLimit = (512 + 16) << 10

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
	if c.Image == "" {
		return !imageUpload(r)
	}
	return imageUpload(r) && len(data)-len(c.Image) <= 16384 && c.validImage()
}

func (c Command) validImage() bool {
	if c.Image == "" {
		return true
	}
	if c.Action != "start" || c.TaskID != "" || (c.Parent == "" && (c.OneShot == nil || !(c.Tool == "Claude Code" && !c.OneShot.Native || c.Tool == "Codex" && c.OneShot.Native))) {
		return false
	}
	kind, data, ok := strings.Cut(c.Image, ",")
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
