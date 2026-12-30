package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestReplicaHealth(t *testing.T) {
	r := &replica{}
	expect := func(path string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want {
			t.Fatalf("%s returned %d instead of %d", path, w.Code, want)
		}
	}
	expect("/livez", 503)
	r.live.Store(true)
	expect("/livez", 200)
	expect("/readyz", 503)
	expect("/events", 503)
	expect("/api", 503)
	mux := http.NewServeMux()
	mux.HandleFunc("/api", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) })
	r.leader.Store(mux)
	expect("/readyz", 200)
	expect("/api", 401)
	r.leader.Store(nil)
	expect("/readyz", 503)
}
func TestSecretFile(t *testing.T) {
	const name = "SYNAXIS_TEST_CONFIG"
	p := filepath.Join(t.TempDir(), "secret")
	t.Setenv(name, "")
	t.Setenv(name+"_FILE", p)
	if _, err := setting(name); err == nil {
		t.Fatal("missing file ignored")
	}
	if err := os.WriteFile(p, []byte("test value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if v, err := setting(name); err != nil || v != "test value" {
		t.Fatal("file not read")
	}
	t.Setenv(name, "conflict")
	if _, err := setting(name); err == nil {
		t.Fatal("ambiguous value")
	}
}
