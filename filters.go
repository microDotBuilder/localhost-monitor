//go:build darwin

package main

import (
	"fmt"
	"strings"
)

func listenerIsLoopbackOnly(l Listener) bool {
	if len(l.Addrs) == 0 {
		return false
	}
	for _, a := range l.Addrs {
		if a != "127.0.0.1" && a != "::1" {
			return false
		}
	}
	return true
}

func listenerMatchesQuery(l Listener, query string, cmdlineCache map[int]cmdlineCacheEntry) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}

	cmdline := ""
	if ent, ok := cmdlineCache[l.PID]; ok && ent.ok {
		cmdline = ent.cmdline
	}

	// Keep this simple: case-insensitive substring match across all common columns.
	hay := strings.ToLower(fmt.Sprintf(
		"port=%d command=%s pid=%d addr=%s cmdline=%s",
		l.Port,
		l.Command,
		l.PID,
		strings.Join(l.Addrs, ","),
		cmdline,
	))
	return strings.Contains(hay, q)
}

func filterListeners(listeners []Listener, loopbackOnly bool, query string, cmdlineCache map[int]cmdlineCacheEntry) []Listener {
	q := strings.TrimSpace(query)
	out := make([]Listener, 0, len(listeners))
	for _, l := range listeners {
		if loopbackOnly && !listenerIsLoopbackOnly(l) {
			continue
		}
		if q != "" && !listenerMatchesQuery(l, q, cmdlineCache) {
			continue
		}
		out = append(out, l)
	}
	return out
}
