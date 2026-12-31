//go:build !controlplane

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// This extension is never included in a Session, Report or task. The worker
// keeps the small shared replay window separate from this local archive.
type turnArchive struct {
	Prompt        string
	ImageAttached bool
	Offset        int64
	Events        []byte
	Decisions     []permissionDecision
}

func (t *turnArchive) write(chunk []byte) {
	const maxBytes = 256 << 10
	t.Events = append(t.Events, chunk...)
	if excess := len(t.Events) - maxBytes; excess > 0 {
		t.Offset += int64(excess)
		t.Events = t.Events[excess:]
	}
}

func archiveCommand(args []string, out io.Writer) error {
	f := flag.NewFlagSet("archive", flag.ContinueOnError)
	name := f.String("client", "", "client name")
	server := f.String("server", "", "control plane URL")
	f.Usage = func() { fmt.Fprintln(f.Output(), "Usage: synaxis archive [-client NAME -server URL] [TURN_ID]") }
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() > 1 || f.NArg() == 1 && !valid.MatchString(f.Arg(0)) {
		return errors.New("provide one turn ID or omit it to list turns")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	key := os.Getenv("SYNAXIS_RESUME_KEY_FILE")
	if key == "" {
		return errors.New("set SYNAXIS_RESUME_KEY_FILE to the client recovery key file")
	}
	if *name == "" || *server == "" {
		clients, err := localClients(home, *name, *server)
		if err != nil {
			return err
		}
		if len(clients) != 1 {
			return errors.New("select one client with -client NAME and -server URL")
		}
		*name, *server = clients[0].Name, clients[0].Server
	}
	if !valid.MatchString(*name) {
		return errors.New("invalid client name")
	}
	store, err := openRecovery(filepath.Join(home, ".synaxis"), key, *name, *server)
	if err != nil {
		return err
	}
	rows, err := store.read()
	if err != nil {
		return err
	}
	// Raw events can include provider IDs. Export only the selected turn.
	enc := json.NewEncoder(out)
	for _, r := range rows {
		if r.Transcript == nil {
			continue
		}
		if f.NArg() == 0 {
			if _, err := fmt.Fprintf(out, "%s  %s  %s  %s\n", r.ID, r.Saved.Format(time.RFC3339), r.Tool, r.Profile); err != nil {
				return err
			}
		} else if r.ID == f.Arg(0) {
			t := r.Transcript
			return enc.Encode(map[string]any{"id": r.ID, "parent": r.Parent, "tool": r.Tool, "profile": r.Profile, "saved": r.Saved, "prompt": t.Prompt, "imageAttached": t.ImageAttached, "offset": t.Offset, "events": string(t.Events), "decisions": t.Decisions})
		}
	}
	if f.NArg() > 0 {
		return errors.New("turn not retained in the local transcript archive")
	}
	return nil
}
