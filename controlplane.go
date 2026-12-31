//go:build controlplane

package main

import "flag"

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "server address")
	importDir := flag.String("import-state", "", "import file state into an empty PostgreSQL database and exit")
	version := flag.Bool("version", false, "print Synaxis build revision and exit")
	stateOperation := stateFlags()
	flag.Parse()
	if stateOperation() {
		return
	}
	if *version {
		printVersion()
		return
	}
	if *importDir != "" {
		runImport(*importDir)
		return
	}
	serve(*listen)
}
