// Package datafile reads and writes the small JSON files choboterm keeps
// between runs (settings, sessions, history) so that a crash, a second
// choboterm or a hand edit doesn't cost the user what is in them.
package datafile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// tries and pause cover the moment another choboterm replaces the file: on
// Windows reading or renaming it then fails with a sharing violation.
const (
	tries = 5
	pause = 20 * time.Millisecond
)

// Read returns the file's contents. A file that isn't there is (nil, nil):
// nothing was saved yet. Any other error means the contents are unknown, and
// the caller must not write a new file from "nothing" over them.
func Read(p string) ([]byte, error) {
	var err error
	for i := 0; i < tries; i++ {
		var data []byte
		if data, err = os.ReadFile(p); err == nil {
			return data, nil
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		time.Sleep(pause)
	}
	return nil, err
}

// Write replaces p in one step: a reader sees the old file or the new one,
// never half of it, and a crash while writing leaves the old one. The
// temporary file has a name of its own, so two writers don't share it.
func Write(p string, data []byte) error {
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, filepath.Base(p)+".*.tmp") // 0600
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	for i := 0; err == nil; i++ {
		if err = os.Rename(tmp, p); err == nil {
			return nil
		}
		if i+1 >= tries {
			break
		}
		err = nil
		time.Sleep(pause)
	}
	_ = os.Remove(tmp)
	return err
}

// now is the clock for KeepBroken's file names (tests replace it).
var now = time.Now

// KeepBroken copies a file that can't be understood to
// "<p>.broken-<yyyymmdd-hhmmss>" before it is written anew, so what the user
// had (sessions, macros) can still be recovered by hand. It returns the
// copy's path.
func KeepBroken(p string, data []byte) (string, error) {
	keep := p + ".broken-" + now().Format("20060102-150405")
	return keep, os.WriteFile(keep, data, 0o600)
}
