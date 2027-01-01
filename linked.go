//go:build !controlplane

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type profileLink struct {
	Path   string
	System bool
}

func providerTool(s string) string {
	return map[string]string{"codex": "Codex", "claude": "Claude Code", "hermes": "Hermes"}[s]
}

func linkRoot(home, client, server string) string {
	return filepath.Join(home, ".synaxis", "links", pairDigest(strings.TrimRight(server, "/")+"\x00"+client))
}
func linkPath(root, tool, name string) string {
	return filepath.Join(root, binaries[tool]+"-"+name+".json")
}

func external(name string) bool { return strings.HasPrefix(strings.ToLower(name), "ext-") }

// Honor managed profiles created before the ext- namespace was introduced.
// An unlinked reference must never silently turn into a fresh managed profile.
func linkName(root, tool, name string) bool {
	if !external(name) {
		return false
	}
	if !valid.MatchString(name) || binaries[tool] == "" {
		return true
	}
	for _, candidate := range []string{name, archivedPrefix + name} {
		if info, err := os.Lstat(filepath.Join(root, tool, candidate)); err == nil && info.IsDir() {
			return false
		}
	}
	return true
}
func (l profileLink) validate() error {
	if l.Path == "" || !validWorkspace(l.Path) {
		return errors.New("expected an absolute provider directory")
	}
	resolved, err := filepath.EvalSymlinks(l.Path)
	info, e := os.Stat(l.Path)
	if err != nil || e != nil || !info.IsDir() || resolved != l.Path {
		return errors.New("external profile directory missing or changed")
	}
	return nil
}

func configureLink(home, client, server string, args []string, remove bool) error {
	if !valid.MatchString(client) || len(args) < 2 || len(args) > 3 || remove && len(args) != 2 || providerTool(args[0]) == "" || !valid.MatchString(args[1]) || !valid.MatchString("ext-"+args[1]) {
		return errors.New("use -client NAME -server URL -link codex|claude|hermes ALIAS [ABSOLUTE_DIRECTORY] or -unlink TOOL ALIAS")
	}
	tool, name := providerTool(args[0]), "ext-"+args[1]
	root := linkRoot(home, client, server)
	path := linkPath(root, tool, name)
	if remove {
		return os.Remove(path)
	}
	for _, n := range []string{name, archivedPrefix + name} {
		if _, err := os.Lstat(filepath.Join(home, ".synaxis", "profiles", tool, n)); !os.IsNotExist(err) {
			return errors.New("name conflicts with a managed profile")
		}
	}
	l := profileLink{System: len(args) == 2}
	if l.System {
		l.Path = filepath.Join(home, "."+args[0])
	} else {
		l.Path = args[2]
	}
	if !filepath.IsAbs(l.Path) {
		return errors.New("use an absolute directory")
	}
	resolved, err := filepath.EvalSymlinks(l.Path)
	if err != nil {
		return err
	}
	l.Path = resolved
	if err = l.validate(); err != nil {
		return err
	}
	managed, _ := filepath.Abs(filepath.Join(home, ".synaxis"))
	if real, e := filepath.EvalSymlinks(managed); e == nil {
		managed = real
	}
	if l.Path == managed || strings.HasPrefix(l.Path, managed+"/") || strings.HasPrefix(managed, l.Path+"/") || l.Path == "/" {
		return errors.New("choose a provider folder outside Synaxis storage")
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(l)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		os.Remove(path)
		return errors.New("could not save profile link")
	}
	fmt.Println("Shared profile", name, "with", client)
	return nil
}

func (a *agent) link(tool, name string) (profileLink, error) {
	var l profileLink
	if a.links == "" || !linkName(a.root, tool, name) || !valid.MatchString(name) || providerTool(binaries[tool]) == "" {
		return l, errors.New("invalid profile link")
	}
	data, err := privateFile(linkPath(a.links, tool, name))
	if err != nil || json.Unmarshal(data, &l) != nil {
		return l, errors.New("profile link unavailable on this client")
	}
	return l, l.validate()
}
func (a *agent) addLinks(info *machineInfo) {
	if a.links == "" {
		return
	}
	entries, _ := os.ReadDir(a.links)
	for _, tool := range a.tools {
		for _, e := range entries {
			name, ok := strings.CutPrefix(e.Name(), binaries[tool]+"-")
			if !ok || !strings.HasSuffix(name, ".json") || len(info.Profiles[tool]) >= 64 {
				continue
			}
			name = strings.TrimSuffix(name, ".json")
			l, err := a.link(tool, name)
			if err != nil {
				continue
			}
			if info.Links == nil {
				info.Links = map[string]map[string]string{}
			}
			if info.Links[tool] == nil {
				info.Links[tool] = map[string]string{}
			}
			kind := "Linked"
			if l.System {
				kind = "System default"
			}
			info.Links[tool][name] = kind
			info.Profiles[tool] = append(info.Profiles[tool], name)
		}
	}
}

func (a *agent) launchEnv(tool, name string) ([]string, error) {
	if !linkName(a.root, tool, name) {
		dir, err := ensureProfile(a.root, tool, name)
		if err != nil {
			return nil, err
		}
		return providerEnv(tool, profileEnv(dir)), nil
	}
	l, err := a.link(tool, name)
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	key := map[string]string{"Codex": "CODEX_HOME", "Claude Code": "CLAUDE_CONFIG_DIR", "Hermes": "HERMES_HOME"}[tool]
	env := []string{"PATH=" + os.Getenv("PATH"), "LANG=en_US.UTF-8", "TERM=xterm-256color", "HOME=" + home}
	// Claude selects a different credential store when the override is set,
	// even when its value is the usual ~/.claude directory.
	if tool == "Claude Code" && l.System {
		resolved, err := filepath.EvalSymlinks(filepath.Join(home, ".claude"))
		if err != nil || resolved != l.Path {
			return nil, errors.New("system Claude profile changed; review its link")
		}
	} else {
		env = append(env, key+"="+l.Path)
	}
	return providerEnv(tool, env), nil
}
