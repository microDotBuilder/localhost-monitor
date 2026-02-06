//go:build darwin

package main

import "testing"

func TestListenerColumns_CmdlineHasMinimumWidth(t *testing.T) {
	cols := listenerColumns(10) // extremely small
	if len(cols) != 5 {
		t.Fatalf("expected 5 columns, got %d", len(cols))
	}
	if cols[4].Title != "Cmdline" {
		t.Fatalf("expected last column to be Cmdline, got %q", cols[4].Title)
	}
	if cols[4].Width < 20 {
		t.Fatalf("expected cmdline width >= 20, got %d", cols[4].Width)
	}
}

func TestListenerColumns_DefaultsWidthWhenNonPositive(t *testing.T) {
	cols := listenerColumns(0)
	if len(cols) != 5 {
		t.Fatalf("expected 5 columns, got %d", len(cols))
	}
	if cols[4].Width < 20 {
		t.Fatalf("expected cmdline width >= 20, got %d", cols[4].Width)
	}
}

func TestTruncateLine(t *testing.T) {
	if got := truncateLine("abc", 0); got != "" {
		t.Fatalf("expected empty for max=0, got %q", got)
	}
	if got := truncateLine("abc", 1); got != "a" {
		t.Fatalf("expected first rune for max=1, got %q", got)
	}
	if got := truncateLine("abc", 3); got != "abc" {
		t.Fatalf("expected no truncation, got %q", got)
	}
	if got := truncateLine("abcdef", 3); got != "ab…" {
		t.Fatalf("expected truncation to 'ab…', got %q", got)
	}
}

