//go:build !controlplane

package main

import (
	"flag"
	"log"
	"os"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "server address")
	name := flag.String("client", "", "client name (enables worker mode)")
	server := flag.String("server", "http://127.0.0.1:8080", "control plane")
	shell := flag.Bool("shell", false, "enable shell sessions")
	flag.Parse()
	if *name != "" {
		key := os.Getenv("SYNAXIS_KEY")
		if !valid.MatchString(*name) || len(key) < 24 {
			log.Fatal("invalid name or missing SYNAXIS_KEY (24+ characters)")
		}
		worker(*name, *server, key, *shell)
		return
	}
	serve(*listen)
}
