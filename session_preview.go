//go:build !controlplane

package main

import (
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"
	"unicode/utf8"
)

// A browser never supplies an address, port or headers. Only an explicitly
// configured development server on the worker can supply the preview.
func previewPort() string {
	raw := os.Getenv("SYNAXIS_CHAT_PREVIEW_PORT")
	n, err := strconv.ParseUint(raw, 10, 16)
	if err != nil || n == 0 {
		return ""
	}
	return strconv.Itoa(int(n))
}
func sessionPreview() ([]byte, bool) {
	port := previewPort()
	if port == "" {
		return nil, false
	}
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 16384}, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Get("http://127.0.0.1:" + port + "/")
	if err != nil {
		return nil, false
	}
	defer response.Body.Close()
	kind, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || kind != "text/html" || response.StatusCode != http.StatusOK {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, chatBlock+1))
	return data, err == nil && len(data) <= chatBlock && utf8.Valid(data)
}
