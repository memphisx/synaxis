//go:build !controlplane

package main

import (
	hostnet "github.com/shirou/gopsutil/v4/net"
	"testing"
	"time"
)

func TestNetworkSample(t *testing.T) {
	a := hostnet.IOCountersStat{BytesRecv: 20, BytesSent: 30}
	b := hostnet.IOCountersStat{BytesRecv: 100, BytesSent: 50}
	if networkSample(nil, b, time.Second) != nil || networkSample(&b, a, time.Second) != nil || networkSample(&a, b, 0) != nil {
		t.Fatal("invalid rate exposed")
	}
	if got := networkSample(&a, b, 2*time.Second); got.Receive != 40 || got.Send != 10 {
		t.Fatal(got)
	}
}
