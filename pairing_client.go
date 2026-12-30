//go:build !controlplane

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func pairedFile(home, name, server string) string {
	return filepath.Join(home, ".synaxis", "paired-"+pairDigest(strings.TrimRight(server, "/")+"\x00"+name)+".key")
}

type pendingPair struct{ Key, ID string }

func pairPost(ctx context.Context, c *http.Client, server string, in pairInput) (pair, int, error) {
	data, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, "POST", server+"/pair", bytes.NewReader(data))
	if err != nil {
		return pair{}, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.Do(req)
	if err != nil {
		return pair{}, 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return pair{}, res.StatusCode, fmt.Errorf("pairing returned HTTP %d", res.StatusCode)
	}
	var rows []pair
	if json.NewDecoder(io.LimitReader(res.Body, 2048)).Decode(&rows) != nil || len(rows) != 1 || rows[0].Name != in.Name || !valid.MatchString(rows[0].ID) || len(rows[0].ID) < 20 || in.ID != "" && in.ID != rows[0].ID {
		return pair{}, 200, errors.New("invalid pairing response")
	}
	return rows[0], 200, nil
}

func privateFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("paired client files must be private regular files (0600)")
	}
	return os.ReadFile(path)
}

func clientPair(ctx context.Context, home, name, server string, out io.Writer, delay time.Duration) (string, error) {
	server = strings.TrimRight(server, "/")
	u, err := url.Parse(server)
	if !valid.MatchString(name) || err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("use a valid client name and an HTTP(S) control plane address")
	}
	path := pairedFile(home, name, server)
	if data, err := privateFile(path); err == nil {
		key := strings.TrimSpace(string(data))
		if _, err := hex.DecodeString(key); err != nil || len(key) != 64 {
			return "", errors.New("invalid saved client key")
		}
		return key, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	pending := path + ".pending"
	c := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	var saved pendingPair
	if data, err := privateFile(pending); err == nil {
		if json.Unmarshal(data, &saved) != nil || len(saved.Key) != 64 || len(saved.ID) < 20 {
			return "", errors.New("invalid pending client pairing")
		}
		// Check a resumed request before printing a potentially expired code.
		_, status, err := pairPost(ctx, c, server, pairInput{Action: "poll", Name: name, ID: saved.ID, Digest: pairDigest(saved.Key)})
		if status == http.StatusGone {
			if err := os.Remove(pending); err != nil {
				return "", err
			}
			saved = pendingPair{}
		} else if err != nil {
			return "", err
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if saved.ID == "" {
		var secret [32]byte
		rand.Read(secret[:])
		saved.Key = hex.EncodeToString(secret[:])
		row, status, err := pairPost(ctx, c, server, pairInput{Action: "request", Name: name, Digest: pairDigest(saved.Key)})
		if status == 409 {
			return "", errors.New("client name already registered, pending or reserved. Use the original credential or choose a different name")
		}
		if status == 404 || status == 405 {
			return "", errors.New("this control plane does not support pairing yet. Upgrade the server or use SYNAXIS_KEY_FILE")
		}
		if err != nil {
			return "", err
		}
		saved.ID = row.ID
		if err := saveJSON(pending, saved); err != nil {
			return "", err
		}
	}
	fmt.Fprintf(out, "Open %s → Clients. Approve %s only if the code matches %s (valid for five minutes).\n", server, name, saved.ID[:8])
	for {
		row, status, err := pairPost(ctx, c, server, pairInput{Action: "poll", Name: name, ID: saved.ID, Digest: pairDigest(saved.Key)})
		if status == 410 || row.State == "rejected" {
			os.Remove(pending)
			return "", errors.New("pairing expired or declined. Run the command again to request approval")
		}
		if err == nil && row.State == "active" {
			f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return "", err
			}
			_, err = f.WriteString(saved.Key + "\n")
			if err == nil {
				err = f.Sync()
			}
			closeErr := f.Close()
			if err != nil || closeErr != nil {
				os.Remove(path)
				return "", errors.New("cannot save approved client key")
			}
			os.Remove(pending)
			fmt.Fprintln(out, "Pairing approved. Connecting…")
			return saved.Key, nil
		}
		if err != nil && status != 0 && status < 500 {
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("pairing stopped: %w", ctx.Err())
		case <-time.After(delay):
		}
	}
}
