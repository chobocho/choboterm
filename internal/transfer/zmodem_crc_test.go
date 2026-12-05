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
