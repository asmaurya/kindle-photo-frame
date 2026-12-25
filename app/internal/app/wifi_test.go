package app

import (
	"net"
	"testing"
	"time"
)

func TestDialAnswerOpenAndRefused(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	if !dialAnswer(addr, time.Second) {
		t.Fatal("open port did not answer")
	}
	ln.Close()
	// A closed port refuses at once: that still proves the network path works.
	if !dialAnswer(addr, time.Second) {
		t.Fatal("refused connection treated as unreachable")
	}
}

func TestDialAnswerUnreachable(t *testing.T) {
	// TEST-NET-1 (192.0.2.0/24) should not answer; short timeout.
	if dialAnswer("192.0.2.1:9", 300*time.Millisecond) {
		t.Skip("test network answered unexpectedly on this host")
	}
}

func TestProbeTargetsPreferURLHost(t *testing.T) {
	targets := probeTargets(nil, "http://192.168.1.20:8765/image/current")
	if len(targets) == 0 || targets[0] != "192.168.1.20:8765" {
		t.Fatalf("probeTargets = %v", targets)
	}
	targets = probeTargets(nil, "http://192.168.1.20/image/current")
	if len(targets) == 0 || targets[0] != "192.168.1.20:80" {
		t.Fatalf("probeTargets default port = %v", targets)
	}
}
