//go:build !controlplane

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestCodexAccount(t *testing.T) {
	var in bytes.Buffer
	var result profileCheck
	readCatalogue(&in, strings.NewReader(`{"id":1,"result":{}}
{"id":2,"result":{"data":[{"model":"demo"},{"model":"private","hidden":true},{"model":"invalid id"}],"nextCursor":"page2"}}
{"id":3,"result":{"data":[{"model":"demo"},{"model":"second"}]}}
{"id":4,"result":{"rateLimits":{"primary":{"usedPercent":0,"windowDurationMins":300,"resetsAt":1900000000},"secondary":{"usedPercent":101,"windowDurationMins":12},"email":"private"}}}
`), &result)
	raw, _ := json.Marshal(result)
	if strings.Join(result.Models, ",") != "demo,second" || len(result.Quotas) != 1 || result.Quotas[0].Reset.Unix() != 1900000000 || bytes.Contains(raw, []byte("private")) || !strings.Contains(in.String(), "account/rateLimits/read") {
		t.Fatal(string(raw))
	}
}
