package main

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStateCopy(t *testing.T) {
	src := t.TempDir()
	dst := filepath.Join(t.TempDir(), "backup")
	for _, file := range []string{"desk.json", ".projects.json", ".outbox-desk.json", ".files-project.json", ".metrics-laptop-03.json"} {
		data := "[]"
		if file == ".outbox-desk.json" {
			data = "{}"
		}
		if err := os.WriteFile(filepath.Join(src, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(src, ".key-protected"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := copyState(src, dst); err != nil {
		t.Fatal(err)
	}
	if err := copyState(src, dst); err == nil {
		t.Fatal("overwrote backup")
	}
	rows, err := os.ReadDir(dst)
	if err != nil || len(rows) != 6 {
		t.Fatal(rows, err)
	}
	if err = os.WriteFile(filepath.Join(src, ".projects.json"), []byte("["), 0600); err != nil {
		t.Fatal(err)
	}
	if err = copyState(src, dst+"-bad"); err == nil {
		t.Fatal("accepted malformed data")
	}
	if err = copyState(dst+"-bad", dst+"-partial"); err == nil {
		t.Fatal("copied incomplete data")
	}
}

func TestStateCutover(t *testing.T) {
	raw := os.Getenv("SYNAXIS_TEST_POSTGRES")
	if raw == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", "test_cutover")
	u.RawQuery = q.Encode()
	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("CREATE SCHEMA test_cutover"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP SCHEMA test_cutover CASCADE")
	dir := t.TempDir()
	now := time.Now().UTC().Truncate(time.Minute)
	cpu := 42.0
	if err = saveJSON(filepath.Join(dir, ".metrics-desk-pro-01.json"), []hostSample{{Stamp: now, CPU: &cpu}, {Stamp: now.Add(-26 * time.Hour), CPU: &cpu}}); err != nil {
		t.Fatal(err)
	}
	if err = saveJSON(filepath.Join(dir, ".files-demo.json"), []projectFile{{ID: "id", Name: "demo", Data: []byte{42}, Size: 1}}); err != nil {
		t.Fatal(err)
	}
	if err = importState(t.Context(), dir, u.String()); err != nil {
		t.Fatal(err)
	}
	if err = migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRow("SELECT count(*) FROM synaxis_host_minutes WHERE client='desk-pro' AND cpu=42").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if err = db.QueryRow("SELECT count(*) FROM synaxis_files WHERE project='demo'").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
