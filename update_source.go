//go:build !controlplane

package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const releaseRoot = "https://github.com/memphisx/synaxis/releases/download/"

var stableTag = regexp.MustCompile(`^v(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,2})\.(0|[1-9][0-9]{0,2})$`)
var revisionPattern = regexp.MustCompile(`^[a-f0-9]{40}$`)

const maxArchive = 128 << 20

type clientRelease struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []struct{ Name, Digest string }
}

func (r clientRelease) archive() string {
	return "synaxis-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
}
func (r clientRelease) digest() (string, error) {
	var hash string
	for _, a := range r.Assets {
		if a.Name != r.archive() {
			continue
		}
		d, ok := strings.CutPrefix(a.Digest, "sha256:")
		if _, err := hex.DecodeString(d); !ok || err != nil || len(d) != 64 || hash != "" {
			return "", errors.New("missing or ambiguous release digest")
		}
		hash = d
	}
	if hash == "" {
		return "", errors.New("no verified archive for this platform")
	}
	return hash, nil
}

var releaseHTTP = &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) > 4 || r.URL.Scheme != "https" || r.URL.User != nil {
		return errors.New("invalid release redirect")
	}
	switch r.URL.Host {
	case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return nil
	}
	return errors.New("unexpected release host")
}}

func releaseGet(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := releaseHTTP.Do(req)
	if err != nil {
		return nil, errors.New("cannot contact release service")
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("release service returned HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}
func lookupRelease(ctx context.Context, tag string) (clientRelease, error) {
	var r clientRelease
	path := "latest"
	if tag != "" {
		if !stableTag.MatchString(tag) {
			return r, errors.New("expected a stable tag such as v1.2.3")
		}
		path = "tags/" + tag
	}
	body, err := releaseGet(ctx, "https://api.github.com/repos/memphisx/synaxis/releases/"+path)
	if err != nil {
		return r, err
	}
	defer body.Close()
	if json.NewDecoder(io.LimitReader(body, 2<<20)).Decode(&r) != nil || !stableTag.MatchString(r.Tag) || r.Draft || r.Prerelease || tag != "" && r.Tag != tag {
		return r, errors.New("invalid stable release metadata")
	}
	_, err = r.digest()
	if err == nil {
		err = r.verifyPublisher(ctx)
	}
	return r, err
}
func (r clientRelease) download(ctx context.Context, dst string) error {
	digest, err := r.digest()
	if err != nil {
		return err
	}
	body, err := releaseGet(ctx, releaseRoot+r.Tag+"/"+r.archive())
	if err != nil {
		return err
	}
	defer body.Close()
	f, err := os.CreateTemp(filepath.Dir(dst), ".archive-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(body, maxArchive+1))
	if err != nil || n > maxArchive || hex.EncodeToString(hash.Sum(nil)) != digest {
		return errors.New("release archive digest mismatch")
	}
	if _, err = f.Seek(0, 0); err != nil {
		return err
	}
	return unpackClient(f, dst)
}
func unpackClient(in io.Reader, dst string) error {
	z, err := gzip.NewReader(in)
	if err != nil {
		return err
	}
	defer z.Close()
	tr := tar.NewReader(io.LimitReader(z, maxArchive))
	found := false
	for {
		h, err := tr.Next()
		if err == io.EOF && found {
			return nil
		}
		if err != nil {
			return errors.New("invalid client archive")
		}
		if h.Name != "synaxis" {
			continue
		}
		if found || h.Typeflag != tar.TypeReg || h.Size <= 0 || h.Size > maxArchive {
			return errors.New("invalid client entry")
		}
		found = true
		if err = writeCandidate(dst, tr); err != nil {
			return err
		}
	}
}
func writeCandidate(dst string, in io.Reader) error {
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0700)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(in, maxArchive+1))
	if err != nil || n == 0 || n > maxArchive {
		return errors.New("cannot stage client binary")
	}
	return f.Sync()
}
func copyCandidate(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("expected regular binary")
	}
	return writeCandidate(dst, f)
}
func buildCandidate(ctx context.Context, dst string) error {
	out, err := exec.CommandContext(ctx, "git", "rev-parse", "HEAD").Output()
	rev := strings.TrimSpace(string(out))
	if err != nil || !revisionPattern.MatchString(rev) {
		return errors.New("run --build from a Synaxis checkout")
	}
	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-ldflags", "-X main.buildRevision="+rev+"-dev", "-o", dst, ".")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
func candidateVersion(ctx context.Context, path string) (string, error) {
	b, err := buildinfo.ReadFile(path)
	if err != nil || b.Path != "synaxis" {
		return "", errors.New("expected Synaxis executable")
	}
	m := map[string]string{}
	for _, s := range b.Settings {
		m[s.Key] = s.Value
	}
	if m["GOOS"] != runtime.GOOS || m["GOARCH"] != runtime.GOARCH || strings.Contains(m["-tags"], "controlplane") {
		return "", errors.New("expected native full client for this platform")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-version")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	data, err := cmd.Output()
	rev, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "Synaxis ")
	if err != nil || !ok || rev == "" || len(rev) > 64 || strings.ContainsAny(rev, " \n\r") {
		return "", errors.New("client version probe failed")
	}
	return rev, nil
}
