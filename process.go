//go:build darwin

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"
)

type psResultMsg struct {
	pid     int
	cmdline string
	err     error
}

func psCmd(pid int) tea.Cmd {
	return func() tea.Msg {
		cmd := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "command=")
		out, err := cmd.Output()
		if err != nil {
			return psResultMsg{pid: pid, err: fmt.Errorf("ps pid %d: %w", pid, err)}
		}
		cmdline := strings.TrimSpace(string(bytes.TrimSpace(out)))
		return psResultMsg{pid: pid, cmdline: cmdline, err: nil}
	}
}

type pidResult struct {
	pid int
	err error
}

type KillTarget struct {
	PID     int
	Command string // expected (basename) from lsof, best-effort
	Ports   []int  // ports we expect this PID to be listening on (at least one)
}

type killResultMsg struct {
	sig     syscall.Signal
	results []pidResult
}

func killCmd(targets []KillTarget, sig syscall.Signal, currentUser string, denylist map[string]struct{}) tea.Cmd {
	// Deduplicate by PID and union ports.
	byPID := make(map[int]*KillTarget, len(targets))
	for _, t := range targets {
		if t.PID <= 0 {
			continue
		}
		existing, ok := byPID[t.PID]
		if !ok {
			cp := KillTarget{PID: t.PID, Command: t.Command}
			cp.Ports = append(cp.Ports, t.Ports...)
			byPID[t.PID] = &cp
			continue
		}
		// Prefer keeping an expected command if we have one.
		if existing.Command == "" && t.Command != "" {
			existing.Command = t.Command
		}
		existing.Ports = append(existing.Ports, t.Ports...)
	}
	uniq := make([]KillTarget, 0, len(byPID))
	for _, t := range byPID {
		uniq = append(uniq, *t)
	}
	sort.Slice(uniq, func(i, j int) bool { return uniq[i].PID < uniq[j].PID })

	return func() tea.Msg {
		results := make([]pidResult, 0, len(uniq))
		for _, t := range uniq {
			// Re-validate safety rules at kill-time using lsof:
			// - still owned by current user
			// - not denylisted (by lsof COMMAND)
			// - still has a localhost-reachable LISTEN socket on at least one of the expected ports
			err := verifyStillListening(t.PID, t.Ports, currentUser, denylist)

			if err == nil {
				proc, perr := os.FindProcess(t.PID)
				if perr != nil {
					err = perr
				} else {
					err = proc.Signal(sig)
				}
			}
			results = append(results, pidResult{pid: t.PID, err: err})
		}
		return killResultMsg{sig: sig, results: results}
	}
}

func verifyStillListening(pid int, ports []int, currentUser string, denylist map[string]struct{}) error {
	want := make(map[int]struct{}, len(ports))
	for _, p := range ports {
		if p > 0 && p <= 65535 {
			want[p] = struct{}{}
		}
	}
	if len(want) == 0 {
		return fmt.Errorf("refusing to kill pid %d: no ports provided", pid)
	}

	// Restrict to this PID; if it no longer listens, lsof typically exits non-zero.
	cmd := exec.Command("lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-p", strconv.Itoa(pid))
	out, err := cmd.CombinedOutput()
	text := string(bytes.TrimSpace(out))

	// Parse and apply the same safety filters (owner/denylist/bind-address acceptance).
	listeners, parseErr := ParseLsofListen(text, currentUser, denylist)
	if parseErr != nil {
		// If lsof produced no output, treat it as no longer listening (safe refusal).
		if errors.Is(parseErr, errNoLsofHeader) && text == "" {
			return fmt.Errorf("refusing to kill pid %d: no longer listening", pid)
		}
		// If parsing failed but lsof produced output, surface parsing error.
		return fmt.Errorf("refusing to kill pid %d: %v", pid, parseErr)
	}
	_ = err // Non-zero exit codes can still occur; parsed output is authoritative.

	for _, l := range listeners {
		if l.PID != pid {
			continue
		}
		if _, ok := want[l.Port]; ok {
			return nil
		}
	}

	return fmt.Errorf("refusing to kill pid %d: no longer listening on selected port(s)", pid)
}

type openResultMsg struct {
	err error
}

func openCmd(port int) tea.Cmd {
	return func() tea.Msg {
		if port <= 0 || port > 65535 {
			return openResultMsg{err: fmt.Errorf("invalid port %d", port)}
		}
		url := fmt.Sprintf("http://localhost:%d", port)
		cmd := exec.Command("open", url)
		if err := cmd.Run(); err != nil {
			return openResultMsg{err: fmt.Errorf("open %s: %w", url, err)}
		}
		return openResultMsg{err: nil}
	}
}
