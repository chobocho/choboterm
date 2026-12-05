package sshconn

import (
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"choboterm/internal/sshconn/sshtest"
	"choboterm/internal/terminal"
)

func shortSSHTimeout(t *testing.T, d time.Duration) {
	t.Helper()
	orig := sshTimeout
	sshTimeout = d
	t.Cleanup(func() { sshTimeout = orig })
}

// A server that accepts the connection and never says anything held Dial for
// ever: the timeout only covered dialing.
func TestDialGivesUpOnASilentServer(t *testing.T) {
	shortSSHTimeout(t, 300*time.Millisecond)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close() // held open, silent
		}
	}()
	sshtest.UseKnownHosts(t, ln.Addr().String(), sshtest.Ed25519Signer(t).PublicKey())
	host, p, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(p)
	done := make(chan error, 1)
	go func() {
		_, err := Dial(terminal.ConnectRequest{Host: host, Port: port, Login: "u", Pass: "p", Cols: 80, Rows: 24},
			func(string, string) bool { return true }, nil, nil, nil)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "응답하지 않습니다") {
			t.Fatalf("got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Dial still blocked on a silent server")
	}
}

// The time the user takes over the host key question isn't the server's.
func TestDialWaitsForTheUser(t *testing.T) {
	shortSSHTimeout(t, 300*time.Millisecond)
	sshtest.UseKnownHosts(t, "other.example.com:22", sshtest.Ed25519Signer(t).PublicKey())
	addr := startShellServer(t, sshtest.Ed25519Signer(t))
	host, p, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(p)
	asked := false
	sess, err := Dial(terminal.ConnectRequest{Host: host, Port: port, Login: "u", Pass: "p", Cols: 80, Rows: 24},
		func(string, string) bool {
			asked = true
			time.Sleep(4 * sshTimeout) // reading the fingerprint
			return true
		}, nil, nil, nil)
	if err != nil || !asked {
		t.Fatalf("asked %v: %v", asked, err)
	}
	sess.Close()
}
