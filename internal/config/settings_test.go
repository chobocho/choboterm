package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func useTempSettings(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "settings.json")
	orig := File
	File = func() (string, error) { return file, nil }
	t.Cleanup(func() { File = orig })
	return file
}

// One value of the wrong type (a hand edit: "fontSize": "18") made the whole
// file read as defaults, and the next Update (the window position is saved
// at every exit) wrote the defaults over it: macros, theme, all gone.
func TestOneBadFieldKeepsTheRest(t *testing.T) {
	file := useTempSettings(t)
	if err := Update(func(s *Settings) {
		s.Theme = "solarized"
		s.Macros = []Macro{{Name: "deploy", Key: "F5", Text: "make deploy\n"}}
	}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	edited := strings.Replace(string(data), `"fontSize": 15`, `"fontSize": "18"`, 1)
	if edited == string(data) {
		t.Fatal("test setup: fontSize not found")
	}
	if err := os.WriteFile(file, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}

	got := Load()
	if len(got.Macros) != 1 || got.Theme != "solarized" || got.FontSize != Default().FontSize {
		t.Fatalf("Load: theme %q, %d macro(s), font size %d", got.Theme, len(got.Macros), got.FontSize)
	}
	if err := Update(func(s *Settings) { s.Window = &WindowState{Right: 800, Bottom: 600} }); err != nil {
		t.Fatal(err)
	}
	if got := Load(); len(got.Macros) != 1 || got.Theme != "solarized" || got.Window == nil {
		t.Fatalf("after Update: %+v", got)
	}
}

// A file that isn't JSON any more (cut short) reads as defaults, but what
// was there is kept as a copy before it is written anew.
func TestBrokenSettingsFileIsKept(t *testing.T) {
	file := useTempSettings(t)
	if err := Update(func(s *Settings) { s.Macros = []Macro{{Name: "deploy", Text: "make deploy\n"}} }); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	cut := data[:len(data)-20]
	if err := os.WriteFile(file, cut, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Load(); len(got.Macros) != 0 || got.Theme != Default().Theme {
		t.Fatalf("Load of a broken file: %+v", got)
	}
	// Reading alone keeps no copy and changes nothing.
	if names, _ := filepath.Glob(file + ".broken-*"); len(names) != 0 {
		t.Fatalf("Load made %v", names)
	}
	if err := Update(func(s *Settings) { s.CatIntro = true }); err != nil {
		t.Fatal(err)
	}
	names, _ := filepath.Glob(file + ".broken-*")
	if len(names) != 1 {
		t.Fatalf("copies: %v", names)
	}
	if kept, _ := os.ReadFile(names[0]); string(kept) != string(cut) {
		t.Fatal("the copy isn't the file that was there")
	}
	if !Load().CatIntro {
		t.Fatal("the change wasn't saved")
	}
}

// A settings file that is there but can't be read isn't replaced by defaults.
func TestUnreadableSettingsAreNotReplaced(t *testing.T) {
	file := useTempSettings(t)
	if err := os.Mkdir(file, 0o700); err != nil { // a folder can't be read as a file
		t.Fatal(err)
	}
	if err := Update(func(s *Settings) { s.CatIntro = true }); err == nil {
		t.Fatal("Update wrote over a file it couldn't read")
	}
}

func TestFirstRunOnlyWithoutAFile(t *testing.T) {
	useTempSettings(t)
	FirstRun = func(s *Settings) { s.FontSize = 17 }
	t.Cleanup(func() { FirstRun = nil })
	if got := Load().FontSize; got != 17 {
		t.Fatalf("first run: font size %d", got)
	}
	if err := Update(func(s *Settings) { s.FontSize = 20 }); err != nil {
		t.Fatal(err)
	}
	if got := Load().FontSize; got != 20 {
		t.Fatalf("after saving: font size %d", got)
	}
}
