package datafile

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestReadMissingIsNothing(t *testing.T) {
	dir := t.TempDir()
	if data, err := Read(filepath.Join(dir, "none.json")); data != nil || err != nil {
		t.Fatalf("missing file: %q, %v", data, err)
	}
	// Something that is there but can't be read is an error, not "nothing".
	if _, err := Read(dir); err == nil {
		t.Fatal("reading a folder gave no error")
	}
}

func TestWriteReplacesAndLeavesNoTemp(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "a.json")
	for _, text := range []string{"one", "two"} {
		if err := Write(p, []byte(text)); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(p); string(data) != text {
			t.Fatalf("got %q, want %q", data, text)
		}
	}
	ents, _ := os.ReadDir(filepath.Dir(p))
	if len(ents) != 1 {
		t.Fatalf("left behind: %v", ents)
	}
}

// Writers used to share "<file>.tmp" and failed on each other's file.
func TestWritersDoNotShareTheTempFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.json")
	var wg sync.WaitGroup
	errs := make(chan error, 200)
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				if err := Write(p, []byte(`{"ok":true}`)); err != nil {
					errs <- err
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if data, err := Read(p); err != nil || string(data) != `{"ok":true}` {
		t.Fatalf("got %q, %v", data, err)
	}
}
