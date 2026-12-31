package main

import "testing"

func TestDiscoveryOrigin(t *testing.T) {
	if service, err := advertiseDashboard(""); service != nil || err != nil {
		t.Fatal("discovery enabled by default")
	}
	for raw, want := range map[string]int{"http://desk.local:8080": 8080, "https://example.org/": 443, "http://192.0.2.4": 80, "https://[2001:db8::4]:8443": 8443} {
		origin, port, err := discoveryAddress(raw)
		if err != nil || port != want || origin == "" {
			t.Error(raw, err)
		}
	}
	for _, raw := range []string{"http://localhost:8080", "http://127.0.0.1", "http://0.0.0.0", "http://[::1]", "https://user@desk.local", "http://desk.local:0", "https://example.org/path", "https://example.org?token=example", "https://example.org#x", "http://desk.local:65536", "file:///x", "http://desk.local:"} {
		if _, _, err := discoveryAddress(raw); err == nil {
			t.Error(raw)
		}
	}
}
