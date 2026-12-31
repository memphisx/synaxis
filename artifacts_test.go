package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectFiles(t *testing.T) {
	dir := t.TempDir()
	key := strings.Repeat("x", 24)
	h := newAccounts(nil, dir, key).routes(http.NotFoundHandler(), key)
	archive := func(b bool) {
		t.Helper()
		if err := saveJSON(filepath.Join(dir, ".projects.json"), []project{{ID: "demo", Archived: b}}); err != nil {
			t.Fatal(err)
		}
	}
	archive(false)
	body := []byte{0, 255, 42}
	call := func(method, path, name, token string, code int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/auth/files/"+path, bytes.NewReader(body))
		r.Header.Set("X-Synaxis-Filename", name)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s status %d, want %d", method, path, w.Code, code)
		}
		return w
	}
	call("GET", "demo", "", "", 403)
	call("GET", "other", "", key, 404)
	for _, bad := range []string{"..%2Fescape", "a%00b", "%ff", "%5Cdir", "."} {
		call("POST", "demo", bad, key, 400)
	}
	call("POST", "demo", "test.bin", key, 200)
	w := call("GET", "demo", "", key, 200)
	var files []projectFile
	if json.Unmarshal(w.Body.Bytes(), &files) != nil || len(files) != 1 || files[0].Size != 3 || files[0].Data != nil {
		t.Fatal(w.Body.String())
	}
	url := "demo?id=" + files[0].ID
	archive(true)
	call("DELETE", url, "", key, 409)
	call("POST", "demo", "test.bin", key, 409)
	w = call("GET", url, "", key, 200)
	if !bytes.Equal(w.Body.Bytes(), body) || w.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("unsafe or broken download")
	}
	archive(false)
	call("DELETE", url, "", key, 200)
	call("GET", url, "", key, 404)
	body = make([]byte, artifactLimit+1)
	call("POST", "demo", "huge", key, 413)
	body = body[:1]
	for range 16 {
		call("POST", "demo", "file", key, 200)
	}
	call("POST", "demo", "file", key, 409)
}
