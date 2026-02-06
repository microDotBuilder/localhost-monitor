//go:build darwin

package main

import (
	"strings"
	"testing"
)

func TestVerifyStillListening_RefusesWhenNoPortsProvided(t *testing.T) {
	err := verifyStillListening(1234, nil, "alice", map[string]struct{}{})
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "no ports provided") {
		t.Fatalf("expected error to mention no ports provided, got %v", err)
	}
}

func TestVerifyStillListening_RefusesWhenAllPortsInvalid(t *testing.T) {
	err := verifyStillListening(1234, []int{0, -1, 70000, 999999}, "alice", map[string]struct{}{})
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "no ports provided") {
		t.Fatalf("expected error to mention no ports provided, got %v", err)
	}
}

func TestOpenCmd_InvalidPortsFailFast(t *testing.T) {
	tests := []int{0, -1, 65536, 999999}
	for _, p := range tests {
		msg := openCmd(p)()
		res, ok := msg.(openResultMsg)
		if !ok {
			t.Fatalf("expected openResultMsg for port %d, got %T", p, msg)
		}
		if res.err == nil {
			t.Fatalf("expected error for invalid port %d, got nil", p)
		}
		if !strings.Contains(res.err.Error(), "invalid port") {
			t.Fatalf("expected invalid port error for %d, got %v", p, res.err)
		}
	}
}

