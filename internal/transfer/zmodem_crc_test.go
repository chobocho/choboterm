package transfer

import (
	"bytes"
	"context"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"
)

// A receiver asking for the file's CRC twice got the CRC of nothing the
// second time: the first answer had read the file to its end.
func TestZmodemSendAnswersZCRCTwice(t *testing.T) {
	body := bytes.Repeat([]byte("choboterm"), 1000)
	file := filepath.Join(t.TempDir(), "f.bin")
	if err := os.WriteFile(file, body, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sender, rcv := pipePeers(ctx, false)
	go func() { _ = ZmodemSend(sender, []string{file}, ZmodemOptions{Progress: noProgress}) }()

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(rcv.sendHex(flagHeader(zRINIT, zfCANFDX|zfCANOVIO|zfCANFC32)))
	var got []uint32
	for len(got) < 2 {
		h, err := rcv.readHeader()
		must(err)
		switch h.typ {
		case zFILE:
			_, _, err := rcv.readData(4096)
			must(err)
			must(rcv.sendHex(zmHeader{typ: zCRC}))
		case zCRC:
			got = append(got, uint32(h.pos()))
			// Anything but ZRPOS or ZSKIP makes the sender offer the file again.
			must(rcv.sendHex(zmHeader{typ: zNAK}))
		}
	}
	if want := crc32.ChecksumIEEE(body); got[0] != want || got[1] != want {
		t.Fatalf("ZCRC answers %08x %08x, want %08x both times", got[0], got[1], want)
	}
}

// Positions past 4 GiB arrive as their low 32 bits.
func TestZmodemPositionsPast4GiB(t *testing.T) {
	const gib = int64(1) << 30
	for _, offset := range []int64{0, 16384, 4*gib - 1, 4*gib + 16384, 9*gib + 5} {
		h := posHeader(zDATA, offset)
		if !h.at(offset) {
			t.Errorf("header for %d isn't at %d", offset, offset)
		}
		if h.at(offset + 1024) {
			t.Errorf("header for %d is at %d", offset, offset+1024)
		}
		// A ZRPOS a little behind or ahead of where the sender is.
		for _, around := range []int64{offset, offset + 64*1024, offset + gib, max(0, offset-gib)} {
			if got := h.posNear(around); got != offset {
				t.Errorf("posNear(%d) for %d = %d", around, offset, got)
			}
		}
	}
	// Just over the 4 GiB line, asked to go back before it.
	if got := posHeader(zRPOS, 4*gib-4096).posNear(4*gib + 8192); got != 4*gib-4096 {
		t.Errorf("back across 4 GiB: %d", got)
	}
}
