package transfer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"choboterm/internal/testutil"
)

func noProgress(XferProgress) {}

// pipePeers connects two zmPeers back to back.
func pipePeers(ctx context.Context, escAll bool) (*ZmodemPeer, *ZmodemPeer) {
	ab := make(chan []byte, 4096)
	ba := make(chan []byte, 4096)
	send := func(ch chan []byte) func([]byte) error {
		return func(b []byte) error {
			ch <- append([]byte(nil), b...)
			return nil
		}
	}
	a := &ZmodemPeer{Ctx: ctx, In: ba, Write: send(ab), EscAll: escAll, Timeout: 5 * time.Second}
	b := &ZmodemPeer{Ctx: ctx, In: ab, Write: send(ba), EscAll: escAll, Timeout: 5 * time.Second}
	return a, b
}

func TestZmodemLoopback(t *testing.T) {
	for _, escAll := range []bool{false, true} {
		src := t.TempDir()
		dst := t.TempDir()
		files := map[string][]byte{
			"big.bin":   testutil.Payload(300_000, 1), // several windows
			"empty.txt": {},
			"한글.txt":    []byte("안녕\r\n\x18\x11\x13\xff\x7f"),
		}
		var paths []string
		for name, data := range files {
			p := filepath.Join(src, name)
			if err := os.WriteFile(p, data, 0o644); err != nil {
				t.Fatal(err)
			}
			paths = append(paths, p)
		}

		ctx, cancel := context.WithCancel(context.Background())
		sender, receiver := pipePeers(ctx, escAll)
		errc := make(chan error, 1)
		go func() { errc <- ZmodemSend(sender, paths, ZmodemOptions{Progress: noProgress}) }()

		saved, err := ZmodemReceive(receiver, ZmodemOptions{Dir: dst, Progress: noProgress})
		if err != nil {
			t.Fatalf("escAll=%v receive: %v", escAll, err)
		}
		if err := <-errc; err != nil {
			t.Fatalf("escAll=%v send: %v", escAll, err)
		}
		cancel()

		if len(saved) != len(files) {
			t.Fatalf("saved %v", saved)
		}
		for name, want := range files {
			got, err := os.ReadFile(filepath.Join(dst, name))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("escAll=%v %s: %d bytes, want %d", escAll, name, len(got), len(want))
			}
		}
	}
}

func TestZmodemDetection(t *testing.T) {
	i, recv := FindZmodemStart([]byte("rz\r**\x18B00000000000000\r\x8a\x11"))
	if i != 3 || !recv {
		t.Fatalf("sz start: %d %v", i, recv)
	}
	i, recv = FindZmodemStart([]byte("rz waiting to receive.**\x18B0100000023be50\r\x8a\x11"))
	if i != 22 || recv {
		t.Fatalf("rz start: %d %v", i, recv)
	}
	if n := PartialSigSuffix([]byte("abc**\x18")); n != 3 {
		t.Fatalf("partial = %d", n)
	}
	if n := PartialSigSuffix([]byte("abc")); n != 0 {
		t.Fatalf("partial = %d", n)
	}
}

func TestSanitizeFileName(t *testing.T) {
	for in, want := range map[string]string{
		"../../etc/passwd": "passwd",
		`C:\x\evil.txt`:    "evil.txt",
		"a:b?.txt":         "a_b_.txt",
		"..":               "zmodem.bin",
		"보고서.hwp":          "보고서.hwp",
	} {
		if got := sanitizeFileName(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

// ---- interoperability with real lrzsz through WSL ----
//
//	CHOBOTERM_LRZSZ=/tmp/lrzsz/x/usr/bin go test -run ZmodemLrzsz -v
//
// (In Git Bash also set MSYS2_ENV_CONV_EXCL=CHOBOTERM_LRZSZ so the path isn't rewritten.)
// The directory must contain sz and rz (e.g. from `apt-get download lrzsz && dpkg -x`).

func wslPeer(t *testing.T, ctx context.Context, script string, escAll bool) (*ZmodemPeer, *exec.Cmd) {
	t.Helper()
	cmd := exec.Command("wsl.exe", "--", "sh", "-c", script)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	in := make(chan []byte, 1024)
	go func() {
		defer close(in)
		buf := make([]byte, 32*1024)
		for {
			n, err := stdout.Read(buf)
			if n > 0 {
				in <- append([]byte(nil), buf[:n]...)
			}
			if err != nil {
				return
			}
		}
	}()
	p := &ZmodemPeer{Ctx: ctx, In: in, EscAll: escAll, Timeout: 10 * time.Second,
		Write: func(b []byte) error { _, err := stdin.Write(b); return err }}
	return p, cmd
}

func TestZmodemLrzsz(t *testing.T) {
	bin := os.Getenv("CHOBOTERM_LRZSZ")
	if bin == "" {
		t.Skip("CHOBOTERM_LRZSZ not set")
	}
	big := testutil.Payload(500_000, 7)
	small := []byte("hello\r\n\x18\x11\x13\xff")

	testutil.WSLRun(t, "rm -rf /tmp/zt && mkdir -p /tmp/zt/out /tmp/zt/in", nil)
	testutil.WSLRun(t, "cat > /tmp/zt/out/big.bin", big)
	testutil.WSLRun(t, "cat > /tmp/zt/out/한글.txt", small)

	for _, escAll := range []bool{false, true} {
		// Remote sz -> us.
		ctx := context.Background()
		dst := t.TempDir()
		p, cmd := wslPeer(t, ctx, bin+"/sz -q /tmp/zt/out/big.bin /tmp/zt/out/한글.txt", escAll)
		saved, err := ZmodemReceive(p, ZmodemOptions{Dir: dst, Progress: noProgress})
		if err != nil {
			t.Fatalf("escAll=%v receive from sz: %v", escAll, err)
		}
		if err := cmd.Wait(); err != nil {
			t.Fatalf("sz exit: %v", err)
		}
		if len(saved) != 2 {
			t.Fatalf("saved %v", saved)
		}
		for name, want := range map[string][]byte{"big.bin": big, "한글.txt": small} {
			got, err := os.ReadFile(filepath.Join(dst, name))
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("escAll=%v from sz %s: %d bytes, err %v", escAll, name, len(got), err)
			}
		}

		// Us -> remote rz.
		src := t.TempDir()
		up1 := filepath.Join(src, "up.bin")
		up2 := filepath.Join(src, "올림.txt")
		os.WriteFile(up1, big, 0o644)
		os.WriteFile(up2, small, 0o644)
		testutil.WSLRun(t, "rm -f /tmp/zt/in/*", nil)
		p, cmd = wslPeer(t, ctx, "cd /tmp/zt/in && "+bin+"/rz -q", escAll)
		if err := ZmodemSend(p, []string{up1, up2}, ZmodemOptions{Progress: noProgress}); err != nil {
			t.Fatalf("escAll=%v send to rz: %v", escAll, err)
		}
		if err := cmd.Wait(); err != nil {
			t.Fatalf("rz exit: %v", err)
		}
		if got := testutil.WSLRun(t, "cat /tmp/zt/in/up.bin", nil); !bytes.Equal(got, big) {
			t.Fatalf("escAll=%v rz up.bin: %d bytes", escAll, len(got))
		}
		if got := testutil.WSLRun(t, "cat /tmp/zt/in/올림.txt", nil); !bytes.Equal(got, small) {
			t.Fatalf("escAll=%v rz 올림.txt: %q", escAll, got)
		}
	}
}

// zfileOffer is what a sender starts a file with: ZFILE and its name and size.
func zfileOffer(name string, size int64) []byte {
	q := &ZmodemPeer{}
	out := q.appendBinHeader(nil, flagHeader(zFILE, zcBIN), true)
	return q.appendData(out, []byte(fmt.Sprintf("%s\x00%d 0 0 0 1 %d\x00", name, size, size)), zCRCW, true)
}

// A name the system refuses (too long) gave an error other than "not exist"
// for every " (n)" candidate, and the search for a free name never ended.
func TestUniquePathEndsOnRefusedName(t *testing.T) {
	dir := t.TempDir()
	done := make(chan string, 1)
	go func() { done <- UniquePath(dir, strings.Repeat("a", 300)+".txt") }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("UniquePath did not return")
	}
	// A name that exists still gets " (1)".
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := filepath.Base(UniquePath(dir, "a.txt")); got != "a (1).txt" {
		t.Fatalf("got %q", got)
	}
}

// The same from a remote sz: receiving must end with an error, not hang.
func TestZmodemReceiveRefusedName(t *testing.T) {
	in := make(chan []byte, 1)
	in <- zfileOffer(strings.Repeat("a", 300)+".txt", 5)
	p := &ZmodemPeer{Ctx: context.Background(), In: in, Write: func([]byte) error { return nil }, Timeout: 50 * time.Millisecond}
	done := make(chan error, 1)
	go func() {
		_, err := ZmodemReceive(p, ZmodemOptions{Dir: t.TempDir(), Progress: noProgress})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a 300-character name was accepted")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ZmodemReceive did not return")
	}
}

// The sender announces a size; it can't write more than that here.
func TestZmodemReceiveStopsAtAnnouncedSize(t *testing.T) {
	dir := t.TempDir()
	q := &ZmodemPeer{}
	input := zfileOffer("small.txt", 10)
	input = append(input, q.appendBinHeader(nil, posHeader(zDATA, 0), true)...)
	for i := 0; i < 20; i++ {
		input = q.appendData(input, bytes.Repeat([]byte{'x'}, 1024), zCRCG, true)
	}
	input = q.appendData(input, nil, zCRCE, true)
	input = append(input, q.appendBinHeader(nil, posHeader(zEOF, 20*1024), true)...)
	in := make(chan []byte, 1)
	in <- input
	p := &ZmodemPeer{Ctx: context.Background(), In: in, Write: func([]byte) error { return nil }, Timeout: 50 * time.Millisecond}
	saved, err := ZmodemReceive(p, ZmodemOptions{Dir: dir, Progress: noProgress})
	if !errors.Is(err, errZmTooMuch) || len(saved) != 0 {
		t.Fatalf("saved %v, err %v", saved, err)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Fatalf("a partial file was left: %v", ents)
	}
}

func TestLocalNameIsOnePathElement(t *testing.T) {
	for _, name := range []string{"../../x", `..\..\x`, "/etc/passwd", "a/b", `a\b`, "..", ".", "", "a\x00b"} {
		got := LocalName(name)
		if got == "" || got == "." || got == ".." || strings.ContainsAny(got, "/\\\x00") || filepath.Base(got) != got {
			t.Errorf("LocalName(%q) = %q", name, got)
		}
	}
	if got := LocalName("보고서 v1.2.txt"); got != "보고서 v1.2.txt" {
		t.Errorf("an ordinary name changed: %q", got)
	}
}
