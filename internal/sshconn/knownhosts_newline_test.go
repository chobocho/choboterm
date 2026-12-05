package sshconn

import (
	"net"
	"os"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh/knownhosts"

	"choboterm/internal/sshconn/sshtest"
	"choboterm/internal/terminal"
)

// known_hosts whose last line has no line break: accepting a new host glued
// its line to that one, the file no longer parsed, and every later
// connection failed.
func TestKnownHostsWithoutFinalNewline(t *testing.T) {
	oldKey := sshtest.Ed25519Signer(t)
	path := sshtest.UseKnownHosts(t, "old.example.com:22", oldKey.PublicKey())
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.TrimRight(string(data), "\r\n")), 0o600); err != nil {
		t.Fatal(err)
	}

	addr := startShellServer(t, sshtest.Ed25519Signer(t))
	host, p, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(p)
	req := terminal.ConnectRequest{Host: host, Port: port, Login: "u", Pass: "p", Cols: 80, Rows: 24}
	sess, err := Dial(req, func(string, string) bool { return true }, nil, nil, nil)
	if err != nil {
		t.Fatalf("first connect: %v", err)
	}
	sess.Close()

	lookup, err := knownhosts.New(path)
	if err != nil {
		t.Fatalf("known_hosts no longer parses: %v", err)
	}
	if err := lookup("old.example.com:22", &net.TCPAddr{IP: net.IPv4(1, 2, 3, 4), Port: 22}, oldKey.PublicKey()); err != nil {
		t.Errorf("old host lost: %v", err)
	}
	asked := false
	sess, err = Dial(req, func(string, string) bool { asked = true; return true }, nil, nil, nil)
	if err != nil {
		t.Fatalf("second connect: %v", err)
	}
	sess.Close()
	if asked {
		t.Error("the new host's key was asked about again")
	}
	// No empty line was added to a file that ended properly.
	after, _ := os.ReadFile(path)
	if strings.Contains(string(after), "\n\n") {
		t.Errorf("empty line in known_hosts:\n%s", after)
	}
}
