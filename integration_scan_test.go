//go:build darwin && integration

package main

import (
	"net"
	"os"
	"os/user"
	"testing"
	"time"
)

func TestIntegration_ScanCmd_FindsLoopbackListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen err: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	port := ln.Addr().(*net.TCPAddr).Port
	pid := os.Getpid()

	u, err := user.Current()
	if err != nil {
		t.Fatalf("user.Current err: %v", err)
	}
	currentUser := u.Username

	deny := map[string]struct{}{}

	var last scanResultMsg
	found := false
	for i := 0; i < 10; i++ {
		msg := scanCmd(currentUser, deny)()
		res, ok := msg.(scanResultMsg)
		if !ok {
			t.Fatalf("expected scanResultMsg, got %T", msg)
		}
		last = res

		if res.err == nil {
			for _, l := range res.listeners {
				if l.Port == port && l.PID == pid {
					found = true
					break
				}
			}
		}

		if found {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}

	if !found {
		t.Fatalf("did not find loopback listener for pid=%d port=%d; last err=%v, last listeners=%d", pid, port, last.err, len(last.listeners))
	}
}

