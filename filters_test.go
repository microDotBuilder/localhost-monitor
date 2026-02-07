//go:build darwin

package main

import "testing"

func TestListenerIsLoopbackOnly(t *testing.T) {
	tests := []struct {
		name string
		in   Listener
		want bool
	}{
		{name: "empty", in: Listener{Addrs: nil}, want: false},
		{name: "v4_only", in: Listener{Addrs: []string{"127.0.0.1"}}, want: true},
		{name: "v6_only", in: Listener{Addrs: []string{"::1"}}, want: true},
		{name: "v4_and_v6", in: Listener{Addrs: []string{"127.0.0.1", "::1"}}, want: true},
		{name: "wildcard_star", in: Listener{Addrs: []string{"*"}}, want: false},
		{name: "wildcard_v4", in: Listener{Addrs: []string{"0.0.0.0"}}, want: false},
		{name: "wildcard_v6", in: Listener{Addrs: []string{"::"}}, want: false},
		{name: "mixed_loopback_and_wildcard", in: Listener{Addrs: []string{"127.0.0.1", "0.0.0.0"}}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := listenerIsLoopbackOnly(tt.in); got != tt.want {
				t.Fatalf("listenerIsLoopbackOnly(%#v) = %v; want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestListenerMatchesQuery(t *testing.T) {
	l := Listener{
		Command: "node",
		PID:     123,
		Port:    3000,
		Addrs:   []string{"127.0.0.1"},
	}
	cache := map[int]cmdlineCacheEntry{
		123: {cmdline: "node /tmp/server.js", ok: true},
	}

	cases := []struct {
		q    string
		want bool
	}{
		{q: "", want: true},
		{q: "   ", want: true},
		{q: "node", want: true},
		{q: "NODE", want: true},      // case-insensitive
		{q: "3000", want: true},      // port
		{q: "pid=123", want: true},   // labeled fields included
		{q: "127.0.0.1", want: true}, // address
		{q: "server.js", want: true}, // cmdline
		{q: "does-not-exist", want: false},
		{q: "8000", want: false},
	}

	for _, tc := range cases {
		if got := listenerMatchesQuery(l, tc.q, cache); got != tc.want {
			t.Fatalf("listenerMatchesQuery(q=%q) = %v; want %v", tc.q, got, tc.want)
		}
	}
}

func TestFilterListeners_CombinesLoopbackAndQuery(t *testing.T) {
	listeners := []Listener{
		{Command: "node", PID: 1, Port: 3000, Addrs: []string{"127.0.0.1"}},
		{Command: "go", PID: 2, Port: 8080, Addrs: []string{"0.0.0.0"}},
	}

	// Loopback-only should exclude wildcard binds.
	got := filterListeners(listeners, true, "", map[int]cmdlineCacheEntry{})
	if len(got) != 1 || got[0].PID != 1 {
		t.Fatalf("expected only pid 1, got %#v", got)
	}

	// Query should match command.
	got = filterListeners(listeners, false, "go", map[int]cmdlineCacheEntry{})
	if len(got) != 1 || got[0].PID != 2 {
		t.Fatalf("expected only pid 2, got %#v", got)
	}

	// Loopback-only + query should still return pid 1 if query matches.
	got = filterListeners(listeners, true, "node", map[int]cmdlineCacheEntry{})
	if len(got) != 1 || got[0].PID != 1 {
		t.Fatalf("expected only pid 1, got %#v", got)
	}
}
