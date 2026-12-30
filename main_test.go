package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHub(t *testing.T) {
	admin, key := strings.Repeat("a", 24), strings.Repeat("b", 24)
	h := hub(admin, map[string]string{"lab": key})
	call := func(path, token, body string, status int) string {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatal(path, w.Code)
		}
		return w.Body.String()
	}
	call("/api", key, "{}", 401)
	call("/sync/lab", admin, "{}", 401)
	sync := func(ack int) []Command {
		b, _ := json.Marshal(Report{Instance: "one", Ack: ack})
		var cs []Command
		if err := json.Unmarshal([]byte(call("/sync/lab", key, string(b), 200)), &cs); err != nil {
			t.Fatal(err)
		}
		return cs
	}
	sync(3)
	call("/api", admin, `{"Node":"lab","Action":"start","Tool":"Shell","Profile":"../home"}`, 400)
	call("/api", admin, `{"Node":"lab","Action":"start","Tool":"Shell","Profile":"work","WorkDir":"/project"}`, 400)
	id := call("/api", admin, `{"Node":"lab","Action":"start","Tool":"Shell","Profile":"work"}`, 200)
	if sync(3)[0].ID != id || sync(3)[0].Seq != 4 || len(sync(4)) != 0 {
		t.Fatal("delivery")
	}
	call("/sync/lab", key, `{"Instance":"one","CanSetWorkDir":true,"Ack":4}`, 200)
	call("/api", admin, `{"Node":"lab","Action":"start","Tool":"Codex","Profile":"work","WorkDir":"relative"}`, 400)
	call("/api", admin, `{"Node":"lab","Action":"start","Tool":"Codex","Profile":"work","WorkDir":"/project x"}`, 200)
	if cs := sync(4); len(cs) != 1 || cs[0].WorkDir != "/project x" {
		t.Fatal(cs)
	}

	run := `{"Node":"lab","Action":"start","Tool":"Codex","Profile":"work","Input":"check project","OneShot":{"Effort":"medium"}}`
	call("/api", admin, run, 400)
	call("/sync/lab", key, `{"Instance":"one","CanRunOnce":true,"Tools":["Codex"],"TaskTools":["Codex"],"Ack":5}`, 200)
	call("/api", admin, run, 200)
	if cs := sync(5); len(cs) != 1 || cs[0].OneShot == nil || cs[0].Input != "check project" {
		t.Fatal(cs)
	}
}
