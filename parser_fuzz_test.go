//go:build darwin

package main

import "testing"

func FuzzSplitHostPortLoose_NoPanic(f *testing.F) {
	seeds := []string{
		"",
		"127.0.0.1:3000",
		"[::1]:8000",
		"::1:8000",
		":::3000",
		"*:3000",
		"0.0.0.0:3000",
		"localhost:3000",
		"127.0.0.1:",
		":3000",
		"notaport",
		"TCP 127.0.0.1:3000 (LISTEN)",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		host, port, ok := splitHostPortLoose(s)
		if ok {
			if host == "" || port == "" {
				t.Fatalf("ok=true but empty host/port: host=%q port=%q", host, port)
			}
		}
	})
}

func FuzzParseLocalhostListenName_NoPanic(f *testing.F) {
	seeds := []string{
		"TCP 127.0.0.1:3000 (LISTEN)",
		"127.0.0.1:3000 (LISTEN)",
		"TCP [::1]:8000 (LISTEN)",
		"TCP ::1:8000 (LISTEN)",
		"TCP *:3000 (LISTEN)",
		"TCP 0.0.0.0:3000 (LISTEN)",
		"TCP [::]:3000 (LISTEN)",
		"TCP :::3000 (LISTEN)",
		"TCP 192.168.1.10:3000 (LISTEN)",
		"TCP localhost:3000 (LISTEN)",
		"TCP 127.0.0.1:abc (LISTEN)",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		addr, port, ok := parseLocalhostListenName(s)
		if ok {
			if addr == "" {
				t.Fatalf("ok=true but empty addr for %q", s)
			}
			if port <= 0 || port > 65535 {
				t.Fatalf("ok=true but invalid port=%d for %q", port, s)
			}
			if !isLocalhostReachableBind(addr) {
				t.Fatalf("ok=true but addr=%q not localhost-reachable for %q", addr, s)
			}
		}
	})
}

func FuzzParseLsofListen_NoPanicAndInvariants(f *testing.F) {
	seeds := []string{
		"",
		"garbage",
		"COMMAND PID USER NAME\n",
		`COMMAND     PID USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
node      1111 alice   20u  IPv6 0x0000000000000000      0t0  TCP [::1]:3000 (LISTEN)
`,
		`COMMAND     PID USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
python3   2222 bob     10u  IPv4 0x0000000000000000      0t0  TCP 127.0.0.1:8000 (LISTEN)
`,
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, out string) {
		currentUser := "alice"
		deny := map[string]struct{}{}
		listeners, err := ParseLsofListen(out, currentUser, deny)
		if err != nil {
			return
		}

		seen := make(map[string]struct{}, len(listeners))
		for _, l := range listeners {
			if l.PID <= 0 {
				t.Fatalf("invalid PID: %#v", l)
			}
			if l.Port <= 0 || l.Port > 65535 {
				t.Fatalf("invalid Port: %#v", l)
			}
			if l.User != currentUser {
				t.Fatalf("listener user invariant violated: %#v", l)
			}
			if l.Command == "" {
				t.Fatalf("empty Command: %#v", l)
			}
			if len(l.Addrs) == 0 {
				t.Fatalf("empty Addrs: %#v", l)
			}
			for _, a := range l.Addrs {
				if !isLocalhostReachableBind(a) {
					t.Fatalf("non-localhost-reachable addr=%q in %#v", a, l)
				}
			}
			k := l.Key()
			if _, dup := seen[k]; dup {
				t.Fatalf("duplicate key %q in listeners: %#v", k, listeners)
			}
			seen[k] = struct{}{}
		}
	})
}

