//go:build !controlplane

package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

var clientChannel = "development"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "-api-turn" {
		apiMain()
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "harness" {
		if err := configureHarness(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-update-channel" {
		fmt.Println(clientChannel)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-update-protocol" {
		fmt.Println("synaxis-update-1", clientProtocol)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "update" {
		if err := updateCommand(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "service" {
		if len(os.Args) < 3 {
			log.Fatal("usage: synaxis service status|restart|install|uninstall|print")
		}
		if os.Args[2] == "restart" {
			if err := updateCommand(append([]string{"restart"}, os.Args[3:]...)); err != nil {
				log.Fatal(err)
			}
			return
		}
		os.Args[1] = "-service"
	}
	if len(os.Args) > 1 && os.Args[1] == "help" {
		fmt.Print(localUsage)
		fmt.Println(updateUsage)
		fmt.Println("       synaxis update policy [manual|managed|automatic]\n       synaxis service status|restart|install|uninstall|print")
		fmt.Println("       synaxis doctor          Check the local client environment\n       synaxis archive -h\n       synaxis scan -h\n       synaxis -help          Server, client and service options")
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "doctor" {
		if len(os.Args) != 2 {
			log.Fatal("usage: synaxis doctor")
		}
		if !clientDoctor(os.Stdout) {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "archive" {
		if err := archiveCommand(os.Args[2:], os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "scan" {
		if err := scanCommand(os.Args[2:], os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && (os.Args[1] == "list" || os.Args[1] == "run" || os.Args[1] == "attach") {
		if err := localCommand(os.Args[1], os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	local := flag.Bool("local", true, "enable a private local terminal broker for synaxis run and attach")
	if len(os.Args) > 1 && os.Args[1] == "-workspace-exec" {
		if err := workspaceExec(os.Args[2:]); err != nil {
			log.Fatal("Cannot start harness in selected workspace: ", err)
		}
		return
	}
	listen := flag.String("listen", "127.0.0.1:8080", "server address")
	name := flag.String("client", "", "client name (enables worker mode)")
	server := flag.String("server", "http://127.0.0.1:8080", "control plane")
	shell := flag.Bool("shell", false, "enable shell sessions")
	mcpName := flag.String("mcp", "", "serve collaboration tools over stdio for this client")
	action := flag.String("profile", "", "local profile operation: setup or status, followed by TOOL NAME")
	importDir := flag.String("import-state", "", "import file state into an empty PostgreSQL database and exit")
	service := flag.String("service", "", "manage the current user client service: print, install, status or uninstall")
	hook := flag.Bool("permission-hook", false, "respond to a local provider permission request")
	version := flag.Bool("version", false, "print Synaxis build revision and exit")
	link := flag.Bool("link", false, "share an existing provider directory: TOOL ALIAS [ABSOLUTE_DIRECTORY]")
	unlink := flag.Bool("unlink", false, "remove a profile reference: TOOL ALIAS")
	stateOperation := stateFlags()
	flag.Parse()
	if stateOperation() {
		return
	}
	if *link || *unlink {
		home, err := os.UserHomeDir()
		if err != nil || *link && *unlink || *name == "" {
			log.Fatal("specify one link operation and -client NAME")
		}
		if err = configureLink(home, *name, *server, flag.Args(), *unlink); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *version {
		printVersion()
		return
	}
	if *hook {
		permissionHook(os.Stdin, os.Stdout)
		return
	}
	if *service != "" {
		if *action != "" || *mcpName != "" || *importDir != "" || flag.NArg() != 0 {
			log.Fatal("service mode cannot be combined with another operation")
		}
		if err := manageLocalClient(*service, *name, *server, *shell, *local); err != nil {
			log.Fatal(err)
		}
		return
	}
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
		startClientLog(*name)
		key := mustSetting("SYNAXIS_KEY")
		if key == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				log.Fatal(err)
			}
			key, err = clientPair(context.Background(), home, *name, *server, os.Stderr, 2*time.Second)
			if err != nil {
				log.Fatal(err)
			}
		}
		if !valid.MatchString(*name) || len(key) < 24 {
			log.Fatal("invalid name or missing SYNAXIS_KEY (24+ characters)")
		}
		worker(*name, *server, key, *shell, *local)
		return
	}
	serve(*listen)
}
