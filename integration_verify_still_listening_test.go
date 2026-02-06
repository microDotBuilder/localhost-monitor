//go:build darwin && integration

package main

import (
	"net"
	"os"
	"os/user"
	"strings"
	"testing"
	"time"
)

func TestIntegration_VerifyStillListening_TracksListenerLifecycle(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen err: %v", err)
	}

	port := ln.Addr().(*net.TCPAddr).Port
	pid := os.Getpid()

	u, err := user.Current()
	if err != nil {
		_ = ln.Close()
		t.Fatalf("user.Current err: %v", err)
	}
	currentUser := u.Username

	deny := map[string]struct{}{}

	// While open, verifyStillListening should eventually succeed.
	var ok bool
	for i := 0; i < 10; i++ {
		if err := verifyStillListening(pid, []int{port}, currentUser, deny); err == nil {
			ok = true
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !ok {
		_ = ln.Close()
		t.Fatalf("expected verifyStillListening to succeed for open listener pid=%d port=%d", pid, port)
	}

	// Close and ensure it eventually refuses.
	if err := ln.Close(); err != nil {
		t.Fatalf("listener close err: %v", err)
	}

	var refused bool
	var lastErr error
	for i := 0; i < 10; i++ {
		err := verifyStillListening(pid, []int{port}, currentUser, deny)
		if err != nil {
			lastErr = err
			if strings.Contains(err.Error(), "no longer listening") {
				refused = true
				break
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !refused {
		t.Fatalf("expected verifyStillListening to refuse after close; lastErr=%v", lastErr)
	}
}

