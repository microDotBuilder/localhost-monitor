//go:build darwin

package main

import (
	"strings"
	"syscall"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestModelUpdate_KillWithNoSelectionSetsErrorStatus(t *testing.T) {
	m, err := newModel()
	if err != nil {
		t.Fatalf("newModel err: %v", err)
	}
	// Make sure we're not in confirmation mode.
	m.confirm = confirmState{}

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m2 := next.(model)

	if m2.statusMsg != "No selection." || !m2.statusIsErr {
		t.Fatalf("expected error status 'No selection.', got msg=%q isErr=%v", m2.statusMsg, m2.statusIsErr)
	}
}

func TestUniqueTargets_DedupesByPIDAndUnionsPorts(t *testing.T) {
	listeners := []Listener{
		{Command: "node", PID: 200, Port: 3000},
		{Command: "node", PID: 200, Port: 3001},
		{Command: "go", PID: 100, Port: 8080},
		{Command: "go", PID: 100, Port: 8080}, // duplicate entry, should still just append once or twice but killCmd will re-dedupe
	}
	targets := uniqueTargets(listeners)
	if len(targets) != 2 {
		t.Fatalf("expected 2 targets, got %d: %#v", len(targets), targets)
	}
	// Sorted by PID ascending.
	if targets[0].PID != 100 || targets[1].PID != 200 {
		t.Fatalf("expected targets sorted by PID (100,200), got %#v", targets)
	}
	if len(targets[0].Ports) == 0 || targets[0].Ports[0] != 8080 {
		t.Fatalf("expected pid 100 to include port 8080, got %#v", targets[0])
	}
	// PID 200 should include both ports.
	has3000 := false
	has3001 := false
	for _, p := range targets[1].Ports {
		if p == 3000 {
			has3000 = true
		}
		if p == 3001 {
			has3001 = true
		}
	}
	if !has3000 || !has3001 {
		t.Fatalf("expected pid 200 to include ports 3000 and 3001, got %#v", targets[1])
	}
}

func TestConfirmForSelected_SIGTERM(t *testing.T) {
	l := Listener{
		Command: "node",
		PID:     1111,
		Port:    3000,
		Addrs:   []string{"127.0.0.1", "::1"},
	}
	c := confirmForSelected(l, syscall.SIGTERM)
	if !c.active {
		t.Fatalf("expected confirm active")
	}
	if c.sig != syscall.SIGTERM {
		t.Fatalf("expected SIGTERM, got %v", c.sig)
	}
	if c.title != "Kill selected" {
		t.Fatalf("unexpected title: %q", c.title)
	}
	if len(c.targets) != 1 || c.targets[0].PID != 1111 || len(c.targets[0].Ports) != 1 || c.targets[0].Ports[0] != 3000 {
		t.Fatalf("unexpected targets: %#v", c.targets)
	}
	if !strings.Contains(c.body, "node (pid 1111)") || !strings.Contains(c.body, "Port 3000") {
		t.Fatalf("unexpected body: %q", c.body)
	}
}

func TestConfirmForSelected_SIGKILL(t *testing.T) {
	l := Listener{Command: "python3", PID: 2222, Port: 8000, Addrs: []string{"127.0.0.1"}}
	c := confirmForSelected(l, syscall.SIGKILL)
	if c.title != "Force kill selected" {
		t.Fatalf("unexpected title: %q", c.title)
	}
	if c.action != confirmForceKillSelected {
		t.Fatalf("unexpected action: %v", c.action)
	}
}

