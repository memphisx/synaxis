package main

import (
	"crypto/rand"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	zeroconf "github.com/libp2p/zeroconf/v2"
)

var discoveryHost = regexp.MustCompile(`^[a-zA-Z0-9.-]+$`)

// Advertise only the address explicitly chosen by the operator. A container's
// listen address or the HTTP Host header may be unusable on the phone.
func discoveryAddress(raw string) (string, int, error) {
	invalid := errors.New("SYNAXIS_DISCOVERY_ORIGIN requires a reachable HTTP or HTTPS origin without a path, credentials or query")
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 240 || strings.ContainsAny(raw, "?#") || u.User != nil || u.Path != "" && u.Path != "/" || strings.HasSuffix(u.Host, ":") || u.Scheme != "http" && u.Scheme != "https" {
		return "", 0, invalid
	}
	host := strings.ToLower(u.Hostname())
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
			return "", 0, invalid
		}
	} else if !discoveryHost.MatchString(host) || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.Contains(host, "..") {
		return "", 0, invalid
	}
	port := 80
	if u.Scheme == "https" {
		port = 443
	}
	if u.Port() != "" {
		port, err = strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return "", 0, invalid
		}
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), port, nil
}

func advertiseDashboard(raw string) (*zeroconf.Server, error) {
	if raw == "" {
		return nil, nil
	}
	origin, port, err := discoveryAddress(raw)
	if err != nil {
		return nil, err
	}
	return zeroconf.Register("Synaxis-"+rand.Text()[:8], "_synaxis._tcp", "local.", port, []string{"origin=" + origin}, nil, zeroconf.TTL(60))
}
