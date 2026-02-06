//go:build darwin

package main

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
)

var errNoLsofHeader = errors.New("lsof output missing header")

type Listener struct {
	Command string
	PID     int
	User    string
	Port    int
	Addrs   []string // e.g. ["127.0.0.1", "::1"]
	NameRaw string   // original lsof NAME field (best-effort, for debugging/status)
}

func (l Listener) Key() string {
	return fmt.Sprintf("%d:%d", l.PID, l.Port)
}

// ParseLsofListen parses output from:
//
//	lsof -nP -iTCP -sTCP:LISTEN
//
// It filters to listeners reachable via localhost, owned by currentUser, excluding denylisted commands.
//
// Accepted bind addresses:
// - Loopback: 127.0.0.1, ::1
// - Wildcard: *, 0.0.0.0, :: (covers :::<port> style)
//
// Results are deduped by (pid, port) and may merge multiple addresses.
func ParseLsofListen(out string, currentUser string, denylist map[string]struct{}) ([]Listener, error) {
	sc := bufio.NewScanner(strings.NewReader(out))

	var headerFields []string
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		// lsof header begins with COMMAND
		if strings.HasPrefix(line, "COMMAND ") || line == "COMMAND" || strings.HasPrefix(line, "COMMAND\t") {
			headerFields = strings.Fields(line)
			break
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(headerFields) == 0 {
		return nil, errNoLsofHeader
	}

	cmdIdx := indexOf(headerFields, "COMMAND")
	pidIdx := indexOf(headerFields, "PID")
	userIdx := indexOf(headerFields, "USER")
	nameIdx := indexOf(headerFields, "NAME")
	if cmdIdx < 0 || pidIdx < 0 || userIdx < 0 || nameIdx < 0 {
		return nil, fmt.Errorf("unexpected lsof header fields: %v", headerFields)
	}

	type agg struct {
		l     Listener
		addrs map[string]struct{}
	}
	byKey := make(map[string]*agg)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) <= nameIdx {
			continue
		}

		command := fields[cmdIdx]
		if _, denied := denylist[strings.ToLower(command)]; denied {
			continue
		}

		pid, err := strconv.Atoi(fields[pidIdx])
		if err != nil || pid <= 0 {
			continue
		}

		user := fields[userIdx]
		if user != currentUser {
			continue
		}

		name := strings.Join(fields[nameIdx:], " ")
		addr, port, ok := parseLocalhostListenName(name)
		if !ok {
			continue
		}

		key := fmt.Sprintf("%d:%d", pid, port)
		a, ok := byKey[key]
		if !ok {
			a = &agg{
				l: Listener{
					Command: command,
					PID:     pid,
					User:    user,
					Port:    port,
					NameRaw: name,
				},
				addrs: make(map[string]struct{}),
			}
			byKey[key] = a
		}
		a.addrs[addr] = struct{}{}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}

	listeners := make([]Listener, 0, len(byKey))
	for _, a := range byKey {
		addrs := make([]string, 0, len(a.addrs))
		for addr := range a.addrs {
			addrs = append(addrs, addr)
		}
		sort.Strings(addrs)
		a.l.Addrs = addrs
		listeners = append(listeners, a.l)
	}

	sort.Slice(listeners, func(i, j int) bool {
		if listeners[i].Port != listeners[j].Port {
			return listeners[i].Port < listeners[j].Port
		}
		if listeners[i].Command != listeners[j].Command {
			return listeners[i].Command < listeners[j].Command
		}
		return listeners[i].PID < listeners[j].PID
	})

	return listeners, nil
}

func indexOf(fields []string, want string) int {
	for i, f := range fields {
		if f == want {
			return i
		}
	}
	return -1
}

// parseLocalhostListenName extracts (addr, port) from lsof NAME field, accepting
// loopback and wildcard binds (localhost-reachable).
//
// Supported examples:
// - "TCP 127.0.0.1:3000 (LISTEN)"
// - "127.0.0.1:3000 (LISTEN)"
// - "TCP [::1]:8000 (LISTEN)"
// - "TCP ::1:8000 (LISTEN)"
// - "TCP *:3000 (LISTEN)"
// - "TCP 0.0.0.0:3000 (LISTEN)"
// - "TCP [::]:3000 (LISTEN)"
// - "TCP :::3000 (LISTEN)"
//
// Excludes any specific non-loopback address (e.g. 192.168.x.y).
func parseLocalhostListenName(name string) (addr string, port int, ok bool) {
	toks := strings.Fields(strings.TrimSpace(name))
	if len(toks) == 0 {
		return "", 0, false
	}

	endpoint := toks[0]
	if endpoint == "TCP" && len(toks) > 1 {
		endpoint = toks[1]
	}

	// Defensive: if endpoint includes "->" (shouldn't for LISTEN), take left side.
	if i := strings.Index(endpoint, "->"); i >= 0 {
		endpoint = endpoint[:i]
	}

	host, portStr, ok := splitHostPortLoose(endpoint)
	if !ok {
		return "", 0, false
	}

	if !isLocalhostReachableBind(host) {
		return "", 0, false
	}

	p, err := strconv.Atoi(portStr)
	if err != nil || p <= 0 || p > 65535 {
		return "", 0, false
	}
	return host, p, true
}

func isLocalhostReachableBind(host string) bool {
	switch host {
	case "127.0.0.1", "::1":
		return true
	case "*", "0.0.0.0", "::":
		return true
	default:
		return false
	}
}

// splitHostPortLoose parses host:port where host may be:
// - IPv4 literal
// - bracketed IPv6 literal
// - unbracketed IPv6 literal (we split on last ':')
func splitHostPortLoose(s string) (host, port string, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", false
	}

	// Strip surrounding parentheses or trailing punctuation (rare, but cheap to handle)
	s = strings.TrimSuffix(s, ",")

	if strings.HasPrefix(s, "[") {
		// [::1]:8000
		rb := strings.Index(s, "]")
		if rb < 0 {
			return "", "", false
		}
		host = s[1:rb]
		rest := s[rb+1:]
		if !strings.HasPrefix(rest, ":") {
			return "", "", false
		}
		port = rest[1:]
		if host == "" || port == "" {
			return "", "", false
		}
		return host, port, true
	}

	// Try net.SplitHostPort for IPv4-style host:port only (it fails on bare ::1:8000).
	if h, p, err := net.SplitHostPort(s); err == nil && h != "" && p != "" {
		return h, p, true
	}

	// Fallback: split on last ':'.
	i := strings.LastIndex(s, ":")
	if i < 0 || i == len(s)-1 {
		return "", "", false
	}
	host = s[:i]
	port = s[i+1:]
	if host == "" || port == "" {
		return "", "", false
	}
	return host, port, true
}
