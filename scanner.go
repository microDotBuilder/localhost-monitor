//go:build darwin

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type scanResultMsg struct {
	listeners []Listener
	at        time.Time
	err       error
}

type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func scanCmd(currentUser string, denylist map[string]struct{}) tea.Cmd {
	// Capture immutable snapshot for the command.
	user := currentUser
	deny := denylist

	return func() tea.Msg {
		at := time.Now()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		cmd := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN")
		out, err := cmd.CombinedOutput()

		// If lsof timed out, surface it.
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return scanResultMsg{at: at, err: fmt.Errorf("lsof timed out")}
		}

		text := string(bytes.TrimSpace(out))
		listeners, parseErr := ParseLsofListen(text, user, deny)

		// Common case: no listeners. lsof may return non-zero and/or empty output.
		if parseErr != nil {
			if errors.Is(parseErr, errNoLsofHeader) && text == "" {
				return scanResultMsg{listeners: nil, at: at, err: nil}
			}
			return scanResultMsg{at: at, err: parseErr}
		}

		// If parsing succeeded, prefer parsed results even if lsof had a non-zero exit code.
		_ = err
		return scanResultMsg{listeners: listeners, at: at, err: nil}
	}
}
