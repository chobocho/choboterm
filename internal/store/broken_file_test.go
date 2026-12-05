package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// brokenCopies returns the contents of the copies kept of file p.
func brokenCopies(t *testing.T, p string) []string {
	t.Helper()
	names, _ := filepath.Glob(p + ".broken-*")
	var out []string
	for _, n := range names {
		data, err := os.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, string(data))
	}
	return out
}

// sessions.json that can't be parsed (a hand edit leaving a trailing comma)
// was read as "no sessions", and the next change wrote that back: every
// saved session was gone without a word.
func TestBrokenSessionsFileIsKept(t *testing.T) {
	useTempHistory(t)
	for _, n := range []string{"one", "two", "three"} {
		if _, err := SaveSession(SavedSession{Name: n, Host: n + ".example.com", Port: 22}, false); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := SessionsFile()
	data, _ := os.ReadFile(p)
	broken := strings.Replace(string(data), "}\n  ],\n  \"servers\"", "},\n  ],\n  \"servers\"", 1)
	if broken == string(data) {
		t.Fatalf("test setup: pattern not found in\n%s", data)
	}
	if err := os.WriteFile(p, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := UpdatePrefs("other.example.com", 22, func(p *ServerPrefs) { p.Theme = "dark" }); err != nil {
		t.Fatal(err)
	}
	copies := brokenCopies(t, p)
	if len(copies) != 1 || copies[0] != broken {
		t.Fatalf("the unreadable file wasn't kept: %d copies", len(copies))
	}
	if got := PrefsFor("other.example.com", 22).Theme; got != "dark" {
		t.Fatalf("the change wasn't saved: theme %q", got)
	}
}

// The same for the history, which holds the saved Telnet passwords.
func TestBrokenHistoryFileIsKept(t *testing.T) {
	file := useTempHistory(t)
	for _, n := range []string{"a", "b", "c"} {
		if err := AddHistory(HostEntry{Host: n, Port: 23}, nil); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(file)
	cut := data[:len(data)/2]
	if err := os.WriteFile(file, cut, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AddHistory(HostEntry{Host: "new", Port: 22}, nil); err != nil {
		t.Fatal(err)
	}
	if copies := brokenCopies(t, file); len(copies) != 1 || copies[0] != string(cut) {
		t.Fatalf("the unreadable file wasn't kept: %d copies", len(copies))
	}
	if got := LoadHistory(); len(got) != 1 || got[0].Host != "new" {
		t.Fatalf("history: %+v", got)
	}
}

// A file that is there but can't be read (another choboterm holds it, no
// permission) must not be replaced by one made from nothing.
func TestUnreadableFilesAreNotReplaced(t *testing.T) {
	file := useTempHistory(t)
	p, _ := SessionsFile()
	// A folder in the file's place can't be read as a file on any system.
	for _, f := range []string{file, p} {
		if err := os.Mkdir(f, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := AddHistory(HostEntry{Host: "new", Port: 22}, nil); err == nil {
		t.Error("AddHistory wrote over a file it couldn't read")
	}
	if err := UpdatePrefs("h", 22, func(p *ServerPrefs) { p.Theme = "dark" }); err == nil {
		t.Error("UpdatePrefs wrote over a file it couldn't read")
	}
}

// Nothing but the file itself stays in the folder after a write.
func TestHistoryWriteLeavesNoTempFile(t *testing.T) {
	file := useTempHistory(t)
	for _, n := range []string{"a", "b"} {
		if err := AddHistory(HostEntry{Host: n, Port: 23}, nil); err != nil {
			t.Fatal(err)
		}
	}
	ents, _ := os.ReadDir(filepath.Dir(file))
	if len(ents) != 1 {
		t.Fatalf("left behind: %v", ents)
	}
}
