//go:build !controlplane

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type localSession struct{ ID, Tool, Profile string }
type localClient struct {
	Name, Server string
	Connected    bool
	Defaults     map[string]string
	Sessions     []localSession
}

func (a *agent) localInfo() localClient {
	a.Lock()
	defer a.Unlock()
	info := localClient{Name: a.localName, Server: a.localServer, Connected: a.connected}
	info.Defaults = map[string]string{}
	for _, tool := range a.tools {
		if providerTool(binaries[tool]) == "" {
			continue
		}
		name, err := a.localDefault(tool)
		if err != nil || name != "" && !a.localProfileAvailable(tool, name) {
			name = "(unavailable)"
		} else if name == "" {
			name = "default"
		}
		info.Defaults[tool] = name
	}
	for _, p := range a.jobs {
		if p.Status == "running" && p.OneShot == nil && providerTool(binaries[p.Tool]) != "" {
			info.Sessions = append(info.Sessions, localSession{p.ID, p.Tool, p.Profile})
		}
	}
	return info
}

func inspectLocal(path string) (localClient, error) {
	var info localClient
	c, err := net.DialTimeout("unix", path, 300*time.Millisecond)
	if err != nil {
		return info, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(time.Second))
	if err = json.NewEncoder(c).Encode(localRequest{Inspect: true}); err != nil {
		return info, err
	}
	err = json.NewDecoder(io.LimitReader(c, 16384)).Decode(&info)
	return info, err
}

func localClients(home, name, server string) ([]localClient, error) {
	server = strings.TrimRight(server, "/")
	path := socketPath(home, "", "")
	dir := filepath.Dir(path)
	if err := privateSocketDir(path); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var clients []localClient
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".sock") || entry.Type()&os.ModeSocket == 0 {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, err := inspectLocal(path)
		if err != nil || !valid.MatchString(info.Name) || path != socketPath(home, info.Name, info.Server) {
			continue
		}
		u, err := url.Parse(info.Server)
		if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		if (name == "" || info.Name == name) && (server == "" || info.Server == server) {
			clients = append(clients, info)
		}
	}
	if len(clients) == 0 {
		return nil, errors.New("no matching local client. Start or restart an updated Synaxis client with local terminals enabled")
	}
	return clients, nil
}

func resolveLocal(home, name, server, id string) (string, error) {
	// Preserve explicit routing for clients predating discovery.
	if name != "" && server != "" {
		path := socketPath(home, name, server)
		return path, privateSocketDir(path)
	}
	clients, err := localClients(home, name, server)
	if err != nil {
		return "", err
	}
	var path string
	for _, client := range clients {
		if id != "" {
			if !slices.ContainsFunc(client.Sessions, func(s localSession) bool { return s.ID == id }) {
				continue
			}
		} else if !client.Connected {
			continue
		}
		if path != "" {
			return "", errors.New("multiple matching clients. Use synaxis list, then select -client NAME or -server URL")
		}
		path = socketPath(home, client.Name, client.Server)
	}
	if path == "" {
		if id != "" {
			return "", errors.New("session unavailable. Run synaxis list to see local sessions")
		}
		return "", errors.New("no matching client connected to a control plane. Check synaxis list")
	}
	return path, nil
}

// Store a name only, scoped to this pairing and separate from provider files.
func (a *agent) localProfilePath(tool string) string {
	return filepath.Join(a.links, ".local-"+binaries[tool]+".json")
}
func (a *agent) localDefault(tool string) (string, error) {
	if a.links == "" || providerTool(binaries[tool]) == "" {
		return "", nil
	}
	raw, err := privateFile(a.localProfilePath(tool))
	if os.IsNotExist(err) {
		return "", nil
	}
	var name string
	if err != nil || json.Unmarshal(raw, &name) != nil || !valid.MatchString(name) {
		return "", fmt.Errorf("cannot read %s local default. Select a profile in Profiles", tool)
	}
	return name, nil
}
func (a *agent) localProfileAvailable(tool, name string) bool {
	if linkName(a.root, tool, name) {
		_, err := a.link(tool, name)
		return err == nil
	}
	st, err := os.Lstat(filepath.Join(a.root, tool, name))
	return err == nil && st.IsDir()
}
func (a *agent) setLocalDefault(c Command) string {
	if a.links == "" {
		return "Client pairing unavailable"
	}
	path := a.localProfilePath(c.Tool)
	if c.Operation == "local-reset" {
		name, err := a.localDefault(c.Tool)
		if err != nil || name != c.Profile {
			return "Local default changed. Refresh Profiles."
		}
		if os.Remove(path) != nil {
			return "Cannot clear the local default"
		}
		return ""
	}
	if !a.localProfileAvailable(c.Tool, c.Profile) {
		return "Choose an available profile"
	}
	if os.MkdirAll(a.links, 0700) != nil || saveJSON(path, c.Profile) != nil {
		return "Cannot save the local default"
	}
	return ""
}
