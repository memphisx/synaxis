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
	mcpName := flag.String("mcp", "", "serve collaboration tools over stdio for this client")
	flag.Parse()
	if *mcpName != "" {
		key := os.Getenv("SYNAXIS_MCP_KEY")
		if !valid.MatchString(*mcpName) || len(key) < 24 || *name != "" {
			log.Fatal("use -mcp NAME and set SYNAXIS_MCP_KEY")
		}
		if err := runMCP(*server, *mcpName, key); err != nil {
			log.Fatal(err)
		}
		return
	}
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
