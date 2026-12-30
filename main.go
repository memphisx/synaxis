//go:build !controlplane

package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "server address")
	name := flag.String("client", "", "client name (enables worker mode)")
	server := flag.String("server", "http://127.0.0.1:8080", "control plane")
	shell := flag.Bool("shell", false, "enable shell sessions")
	mcpName := flag.String("mcp", "", "serve collaboration tools over stdio for this client")
	action := flag.String("profile", "", "local profile operation: setup or status, followed by TOOL NAME")
	importDir := flag.String("import-state", "", "import file state into an empty PostgreSQL database and exit")
	flag.Parse()
	if *importDir != "" {
		runImport(*importDir)
		return
	}
	if *action != "" {
		if *name != "" || *mcpName != "" || flag.NArg() != 2 {
			log.Fatal("usage: synaxis -profile setup|status TOOL NAME")
		}
		home, err := os.UserHomeDir()
		if err != nil {
			log.Fatal(err)
		}
		cmd, err := profileCommand(filepath.Join(home, ".synaxis", "profiles"), *action, flag.Arg(0), flag.Arg(1))
		if err != nil {
			log.Fatal(err)
		}
		if err := cmd.Run(); err != nil {
			log.Fatal(err)
		}
		return
	}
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
