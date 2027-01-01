//go:build !controlplane

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

type chatWriter struct {
	store *recoveryStore
	page  chatPage
}

func (s *recoveryStore) chatDir() string { return s.path + ".chat" }
func (s *recoveryStore) chatFile(id string, index int) string {
	return filepath.Join(s.chatDir(), fmt.Sprintf("%s.%09d", id, index))
}
func (s *recoveryStore) chatScope(id string, index int) []byte {
	return []byte(fmt.Sprintf("%s\x00chat\x00%s\x00%d", s.scope, id, index))
}

var chatFilename = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,48}\.[0-9]{9}$`)

func (s *recoveryStore) expireChat() {
	if info, err := os.Lstat(s.chatDir()); err != nil || !info.IsDir() {
		return
	}
	files, _ := os.ReadDir(s.chatDir())
	for _, f := range files {
		if !chatFilename.MatchString(f.Name()) {
			continue
		}
		if info, e := f.Info(); e == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > s.age {
			_ = os.Remove(filepath.Join(s.chatDir(), f.Name()))
		}
	}
}
func (s *recoveryStore) newChat(c Command) *chatWriter {
	if s == nil || !s.extended || os.Getenv("SYNAXIS_CHAT_HISTORY") != "1" || c.TaskID != "" || c.OneShot == nil || !valid.MatchString(c.ID) {
		return nil
	}
	return &chatWriter{store: s, page: chatPage{ID: c.ID, Parent: c.Parent, Prompt: c.Input}}
}
func (w *chatWriter) write(data []byte, last bool) error {
	for len(data) > 0 || last {
		n := min(chatBlock-len(w.page.Data), len(data))
		w.page.Data = append(w.page.Data, data[:n]...)
		data = data[n:]
		if len(w.page.Data) < chatBlock && !last {
			return nil
		}
		w.page.Last = last && len(data) == 0
		raw, err := json.Marshal(w.page)
		if err != nil {
			return err
		}
		s := w.store
		if err = os.MkdirAll(s.chatDir(), 0700); err != nil {
			return err
		}
		if info, e := os.Lstat(s.chatDir()); e != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			return fmt.Errorf("chat directory must be private")
		}
		sealed := s.cipher.Seal(nil, nil, raw, s.chatScope(w.page.ID, w.page.Index))
		if err = saveJSON(s.chatFile(w.page.ID, w.page.Index), sealed); err != nil {
			return err
		}
		if w.page.Last {
			return nil
		}
		w.page.Index++
		w.page.Prompt = ""
		w.page.Data = nil
	}
	return nil
}
func (s *recoveryStore) readChat(id string, index int) (chatPage, bool) {
	if s == nil || !s.extended || os.Getenv("SYNAXIS_CHAT_HISTORY") != "1" || !valid.MatchString(id) || index < 0 {
		return chatPage{}, false
	}
	path := s.chatFile(id, index)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 512<<10 || time.Since(info.ModTime()) > s.age {
		return chatPage{}, false
	}
	raw, err := os.ReadFile(path)
	var blob []byte
	if err != nil || json.Unmarshal(raw, &blob) != nil {
		return chatPage{}, false
	}
	raw, err = s.cipher.Open(nil, nil, blob, s.chatScope(id, index))
	var page chatPage
	if err != nil || json.Unmarshal(raw, &page) != nil {
		return chatPage{}, false
	}
	return page, true
}
func (a *agent) chatRequest(c Command) {
	i, err := strconv.Atoi(c.Input)
	if err != nil || !valid.MatchString(c.RequestID) {
		return
	}
	page, ok := a.recovery.readChat(c.ID, i)
	if !ok {
		page = chatPage{ID: c.ID, Index: i, Missing: true}
	}
	page.Request = c.RequestID
	a.chatResponse = appendPage(a.chatResponse, &page)
}
