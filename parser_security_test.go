//go:build darwin

package main

import "testing"

func TestParseLsofListen_DenylistIsAppliedCaseInsensitivelyToCommand(t *testing.T) {
	out := `COMMAND     PID USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
NoDe      1234 alice   20u  IPv4 0x0000000000000000      0t0  TCP 127.0.0.1:3000 (LISTEN)
`

	deny := map[string]struct{}{
		"node": {}, // denylist keys are expected to be lowercase
	}

	got, err := ParseLsofListen(out, "alice", deny)
	if err != nil {
		t.Fatalf("ParseLsofListen err: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected denylisted command to be filtered, got %#v", got)
	}
}

func TestParseLsofListen_FiltersToCurrentUserOnly(t *testing.T) {
	out := `COMMAND     PID USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
node      1111 alice   20u  IPv4 0x0000000000000000      0t0  TCP 127.0.0.1:3000 (LISTEN)
node      2222 bob     21u  IPv4 0x0000000000000000      0t0  TCP 127.0.0.1:3001 (LISTEN)
`
	got, err := ParseLsofListen(out, "alice", map[string]struct{}{})
	if err != nil {
		t.Fatalf("ParseLsofListen err: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 listener for alice, got %d: %#v", len(got), got)
	}
	if got[0].PID != 1111 || got[0].Port != 3000 || got[0].User != "alice" {
		t.Fatalf("unexpected listener: %#v", got[0])
	}
}

func TestParseLocalhostListenName_RejectsHostnamesAndNonLoopbackSpecificIPs(t *testing.T) {
	tests := []string{
		"TCP localhost:3000 (LISTEN)",     // hostname not accepted
		"TCP 192.168.1.10:3000 (LISTEN)",  // LAN IP not accepted
		"TCP 10.0.0.5:3000 (LISTEN)",      // private non-loopback not accepted
		"TCP 8.8.8.8:3000 (LISTEN)",       // public IP not accepted
		"TCP 127.0.0.2:3000 (LISTEN)",     // not explicitly allowlisted
		"TCP [fe80::1]:3000 (LISTEN)",     // link-local not accepted
		"TCP [2001:db8::1]:3000 (LISTEN)", // non-loopback v6 not accepted
	}

	for _, in := range tests {
		if addr, port, ok := parseLocalhostListenName(in); ok {
			t.Fatalf("expected %q to be rejected, got (%q,%d,%v)", in, addr, port, ok)
		}
	}
}

func TestParseLsofListen_IgnoresMalformedAndNonListenLookingNAMEFields(t *testing.T) {
	out := `COMMAND     PID USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
node      1111 alice   20u  IPv4 0x0000000000000000      0t0  TCP 127.0.0.1 (LISTEN)
node      1111 alice   20u  IPv4 0x0000000000000000      0t0  TCP 127.0.0.1:abc (LISTEN)
node      1111 alice   20u  IPv4 0x0000000000000000      0t0  TCP 127.0.0.1:-1 (LISTEN)
node      1111 alice   20u  IPv4 0x0000000000000000      0t0  TCP 127.0.0.1:70000 (LISTEN)
node      1111 alice   20u  IPv4 0x0000000000000000      0t0  TCP 127.0.0.1:3000->127.0.0.1:1234 (ESTABLISHED)
node      1111 alice   20u  IPv4 0x0000000000000000      0t0  TCP 127.0.0.1:3000 (LISTEN),
`
	got, err := ParseLsofListen(out, "alice", map[string]struct{}{})
	if err != nil {
		t.Fatalf("ParseLsofListen err: %v", err)
	}

	// Only the last line is a valid LISTEN endpoint after our endpoint extraction rules.
	if len(got) != 1 {
		t.Fatalf("expected 1 listener, got %d: %#v", len(got), got)
	}
	if got[0].Port != 3000 || got[0].PID != 1111 {
		t.Fatalf("unexpected listener: %#v", got[0])
	}
}

