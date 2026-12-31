package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProjectScanValidation(t *testing.T) {
	b, err := openBoard(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b.history = &history{}
	key := strings.Repeat("x", 32)
	post := func(name, token, body string, want int) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/projects/scan/"+name, strings.NewReader(body))
		r.SetPathValue("name", name)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		b.scanProjects(w, r, map[string]string{"a": key, "b": key + "b"})
		if w.Code != want {
			t.Fatalf("got %d want %d", w.Code, want)
		}
	}
	one := `{"Path":"/work/name","Tools":["Codex"]}`
	post("a", "invalid", "["+one+"]", 401)
	post("b", key, "["+one+"]", 401)
	for _, bad := range []string{`{"Path":"relative","Tools":["Codex"]}`, `{"Path":"/dir","Tools":["Shell"]}`, `{"Path":"/dir","Tools":["Codex"],"Client":"b"}`, `{"Path":"/dir","Tools":["Codex","Codex"]}`} {
		post("a", key, "["+one+","+bad+"]", 400)
	}
	if len(b.projects) != 0 {
		t.Fatal("partial import")
	}
	post("a", key, "["+one+","+one+"]", 200)
	post("b", key+"b", "["+one+"]", 200)
	if len(b.projects) != 2 {
		t.Fatal(b.projects)
	}
	b.projects = append(b.projects, make([]project, projectLimit-3)...)
	post("a", key, `[{"Path":"/new","Tools":["Codex"]},{"Path":"/other","Tools":["Codex"]}]`, 409)
	if len(b.projects) != projectLimit-1 {
		t.Fatal("partial import at limit")
	}
}
