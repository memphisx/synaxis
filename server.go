package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Session struct {
	ID, Tool, Profile, Status string
	CPU                       float64
	RSS                       int
	Output                    []byte
	Offset                    int64
}
type Node struct {
	Name     string
	Tools    []string
	Sessions []*Session
	Seen     time.Time
}
type Command struct {
	Node, Action, ID, Tool, Profile, Input string
	Seq                                    int
}
type Report struct {
	Node
	Ack      int
	Instance string
}
type peer struct {
	Node
	instance string
	seq      int
	queue    []Command
}

var valid = regexp.MustCompile("^[a-zA-Z0-9_-]{1,48}$")
var binaries = map[string]string{"Codex": "codex", "Claude Code": "claude", "Hermes": "hermes", "Shell": "/bin/sh"}

func authorized(r *http.Request, key string) bool {
	return len(key) >= 24 && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) == 1
}
func hub(admin string, keys map[string]string) http.Handler {
	mux := http.NewServeMux()
	var mu sync.Mutex
	peers := map[string]*peer{}
	mux.HandleFunc("POST /sync/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if !authorized(r, keys[name]) {
			w.WriteHeader(401)
			return
		}
		var report Report
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&report) != nil || report.Instance == "" {
			w.WriteHeader(400)
			return
		}
		mu.Lock()
		p := peers[name]
		if p == nil || p.instance != report.Instance {
			p = &peer{instance: report.Instance, seq: report.Ack}
			peers[name] = p
		}
		p.Node = report.Node
		p.Name = name
		p.Seen = time.Now()
		for len(p.queue) > 0 && p.queue[0].Seq <= report.Ack {
			p.queue = p.queue[1:]
		}
		data, _ := json.Marshal(p.queue)
		mu.Unlock()
		w.Write(data)
	})
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !authorized(r, admin) {
			w.WriteHeader(401)
			return
		}
		if r.Method == "GET" {
			mu.Lock()
			nodes := map[string]Node{}
			for k, p := range peers {
				nodes[k] = p.Node
			}
			data, _ := json.Marshal(nodes)
			mu.Unlock()
			w.Write(data)
			return
		}
		var c Command
		if r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&c) != nil {
			w.WriteHeader(400)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		p := peers[c.Node]
		if p == nil || time.Since(p.Seen) > 5*time.Second || len(p.queue) >= 64 {
			http.Error(w, "Client unavailable or busy", 409)
			return
		}
		switch c.Action {
		case "start":
			if binaries[c.Tool] == "" || !valid.MatchString(c.Profile) {
				w.WriteHeader(400)
				return
			}
			c.ID = fmt.Sprintf("%x", rand.Text()[:12])
		case "input", "stop":
			if !valid.MatchString(c.ID) {
				w.WriteHeader(400)
				return
			}
		default:
			w.WriteHeader(400)
			return
		}
		p.seq++
		c.Seq = p.seq
		p.queue = append(p.queue, c)
		w.Write([]byte(c.ID))
	})
	mux.Handle("/", http.FileServer(http.Dir("web/dist")))
	return mux
}

func serve(listen string) {
	admin := os.Getenv("SYNAXIS_ADMIN")
	if len(admin) < 24 {
		log.Fatal("set SYNAXIS_ADMIN (24+ characters)")
	}
	keys := map[string]string{}
	used := map[string]bool{admin: true}
	for _, entry := range strings.Split(os.Getenv("SYNAXIS_CLIENTS"), ",") {
		n, k, _ := strings.Cut(entry, "=")
		if !valid.MatchString(n) || len(k) < 24 || used[k] {
			log.Fatal("set SYNAXIS_CLIENTS=name=unique-key (24+ characters)")
		}
		keys[n] = k
		used[k] = true
	}
	log.Println("Control plane listening on", listen)
	s := http.Server{Addr: listen, Handler: hub(admin, keys), ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	log.Fatal(s.ListenAndServe())
}
