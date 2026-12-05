package app

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"choboterm/internal/store"
	"choboterm/internal/web"
)

// Without a window (headless web, or a test) no method may reach the Wails
// runtime: with no window it calls log.Fatal and the server would die. So
// every bound method is called here from a web page, with zero arguments,
// on an App that has no Wails context.
func TestEveryMethodWithoutWindow(t *testing.T) {
	// StartLog writes below the home folder (Documents/choboterm/logs), which
	// is %USERPROFILE% on Windows: with HOME alone every run left two empty
	// logs in the developer's real Documents.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// Hide docker and podman: this test is about the Wails runtime, not the
	// engine. The Windows CI runner has docker installed, and "docker version"
	// there sometimes takes longer than the watchdog below, failing at random.
	t.Setenv("PATH", t.TempDir())
	isolateSettings(t)
	sess := filepath.Join(t.TempDir(), "sessions.json")
	orig := store.SessionsFile
	store.SessionsFile = func() (string, error) { return sess, nil }
	t.Cleanup(func() { store.SessionsFile = orig })
	hist := filepath.Join(t.TempDir(), "hosts.json")
	origH := store.HistoryFile
	store.HistoryFile = func() (string, error) { return hist, nil }
	t.Cleanup(func() { store.HistoryFile = origH })

	f := startTestWeb(t, web.Options{})
	for _, local := range []bool{false, true} {
		c, err := f.w.NewClient(local)
		if err != nil {
			t.Fatal(err)
		}
		c.Close() // a file chooser for a closed page is cancelled at once
		var names []string
		for n := range webMethods {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, name := range names {
			done := make(chan struct{})
			go func() {
				defer close(done)
				_, _ = appHost{f.a}.Invoke(c, name, []json.RawMessage{})
			}()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Errorf("%s (local=%v) didn't return", name, local)
			}
		}
	}
	if f.a.quit.Load() {
		t.Fatal("a page quit the app")
	}
}
