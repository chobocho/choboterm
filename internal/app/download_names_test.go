package app

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"choboterm/internal/transfer"
)

// climbingFS is a server whose listing of /pub holds names that climb out of
// the folder being downloaded.
type climbingFS struct{ names []string }

func (climbingFS) Getwd() (string, error) { return "/", nil }
func (c climbingFS) List(dir string) ([]transfer.FileEntry, error) {
	if dir != "/pub" {
		return nil, nil
	}
	var out []transfer.FileEntry
	for _, n := range c.names {
		out = append(out, transfer.FileEntry{Name: n, Size: 4})
	}
	return out, nil
}
func (climbingFS) Download(string, io.Writer) error      { return nil }
func (climbingFS) Upload(string, io.Reader, int64) error { return nil }
func (climbingFS) Remove(string, bool) error             { return nil }
func (climbingFS) Rename(string, string) error           { return nil }
func (climbingFS) Mkdir(string) error                    { return nil }
func (climbingFS) Close() error                          { return nil }

// A folder download joined the server's names to the local folder as they
// were: "../../x" (and `..\..\x` on Windows) was written outside it.
func TestDownloadFolderStaysInside(t *testing.T) {
	names := []string{`..\..\backslash.txt`, "../../slash.txt", "..", "ok.txt"}
	root := t.TempDir()
	downloads := filepath.Join(root, "a", "downloads")
	if err := os.MkdirAll(downloads, 0o755); err != nil {
		t.Fatal(err)
	}
	a := NewApp()
	a.hooks.emit = func(string, ...interface{}) {}
	a.hooks.downloadDir = downloads
	a.getTab(1).files.fs = climbingFS{names: names}
	res, err := a.FileDownloadMany(1, "/", []transfer.FileEntry{{Name: "pub", IsDir: true}})
	if err != nil || res.Count != len(names) {
		t.Fatalf("downloaded %d of %d: %v", res.Count, len(names), err)
	}
	inside := 0
	err = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !strings.HasPrefix(p, filepath.Join(downloads, "pub")+string(filepath.Separator)) {
			t.Errorf("written outside the folder: %s", p)
		}
		inside++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Each file still arrives, under a name of its own.
	if inside != len(names) {
		t.Errorf("%d files in the folder, want %d", inside, len(names))
	}
}

// The top-level names come from the page, which got them from the server.
func TestDownloadTopNameStaysInside(t *testing.T) {
	root := t.TempDir()
	downloads := filepath.Join(root, "downloads")
	if err := os.MkdirAll(downloads, 0o755); err != nil {
		t.Fatal(err)
	}
	a := NewApp()
	a.hooks.emit = func(string, ...interface{}) {}
	a.hooks.downloadDir = downloads
	a.getTab(1).files.fs = climbingFS{}
	if _, err := a.FileDownloadMany(1, "/", []transfer.FileEntry{{Name: "../top.txt", Size: 4}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "top.txt")); err == nil {
		t.Fatal("written outside the folder")
	}
	if ents, _ := os.ReadDir(downloads); len(ents) != 1 {
		t.Fatalf("downloads holds %v", ents)
	}
}
