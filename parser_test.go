//go:build darwin

package main

import "testing"

func TestParseLsofListen_FiltersAndDedupes(t *testing.T) {
	out := `COMMAND     PID USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
node      1111 alice   20u  IPv6 0x0000000000000000      0t0  TCP [::1]:3000 (LISTEN)
node      1111 alice   21u  IPv4 0x0000000000000000      0t0  TCP 127.0.0.1:3000 (LISTEN)
python3   2222 alice   10u  IPv4 0x0000000000000000      0t0  TCP 0.0.0.0:8000 (LISTEN)
go       3333 alice   11u  IPv4 0x0000000000000000      0t0  TCP *:9000 (LISTEN)
ruby     4444 bob     12u  IPv4 0x0000000000000000      0t0  TCP 127.0.0.1:4000 (LISTEN)
launchd     1 alice   99u  IPv4 0x0000000000000000      0t0  TCP 127.0.0.1:1234 (LISTEN)
`

	deny := map[string]struct{}{
		"launchd": {},
	}
	got, err := ParseLsofListen(out, "alice", deny)
	if err != nil {
		t.Fatalf("ParseLsofListen err: %v", err)
	}

	if len(got) != 3 {
		t.Fatalf("expected 3 listeners, got %d: %#v", len(got), got)
	}
	// Should include:
	// - node 1111 port 3000 (deduped, merged v4+v6 loopback)
	// - python3 2222 port 8000 (0.0.0.0)
	// - go 3333 port 9000 (*)
	// And should exclude:
	// - ruby owned by bob
	// - launchd denylisted

	// Find node:3000 and assert merged addrs contain both loopbacks.
	var node Listener
	found := false
	for _, l := range got {
		if l.Command == "node" && l.PID == 1111 && l.Port == 3000 {
			node = l
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected to find node pid 1111 port 3000, got %#v", got)
	}
	if len(node.Addrs) != 2 {
		t.Fatalf("expected 2 merged addrs for node, got %#v", node.Addrs)
	}
	hasV4 := false
	hasV6 := false
	for _, a := range node.Addrs {
		if a == "127.0.0.1" {
			hasV4 = true
		}
		if a == "::1" {
			hasV6 = true
		}
	}
	if !hasV4 || !hasV6 {
		t.Fatalf("expected node addrs to contain 127.0.0.1 and ::1, got %#v", node.Addrs)
	}
}

func TestParseLoopbackListenName(t *testing.T) {
	tests := []struct {
		in   string
		ok   bool
		addr string
		port int
	}{
		{"TCP 127.0.0.1:3000 (LISTEN)", true, "127.0.0.1", 3000},
		{"127.0.0.1:3000 (LISTEN)", true, "127.0.0.1", 3000},
		{"TCP [::1]:8000 (LISTEN)", true, "::1", 8000},
		{"TCP ::1:8000 (LISTEN)", true, "::1", 8000},
		{"TCP *:3000 (LISTEN)", true, "*", 3000},
		{"TCP 0.0.0.0:3000 (LISTEN)", true, "0.0.0.0", 3000},
		{"TCP [::]:3000 (LISTEN)", true, "::", 3000},
		{"TCP :::3000 (LISTEN)", true, "::", 3000},
		{"TCP 192.168.1.10:3000 (LISTEN)", false, "", 0},
	}

	for _, tt := range tests {
		addr, port, ok := parseLocalhostListenName(tt.in)
		if ok != tt.ok || addr != tt.addr || port != tt.port {
			t.Fatalf("parseLocalhostListenName(%q) = (%q,%d,%v); want (%q,%d,%v)",
				tt.in, addr, port, ok, tt.addr, tt.port, tt.ok)
		}
	}
}
