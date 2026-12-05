package codec

import (
	"bytes"
	"testing"
	"unicode/utf8"
)

// "한글 ─│" in CP949.
var euckrSample = []byte{0xC7, 0xD1, 0xB1, 0xDB, ' ', 0xA6, 0xA1, 0xA6, 0xA2}

func TestCodecDecodeSplitChunks(t *testing.T) {
	c := New(EUCKR)
	var got []byte
	// Feed one byte at a time so every multibyte character is split.
	for _, b := range euckrSample {
		got = append(got, c.Decode([]byte{b})...)
	}
	if string(got) != "한글 ─│" {
		t.Fatalf("got %q", got)
	}
}

func TestCodecDecodeCP949Extension(t *testing.T) {
	c := New(EUCKR)
	// "똠" exists only in CP949 (UHC), not in pure EUC-KR.
	if got := c.Decode([]byte{0x8C, 0x63}); string(got) != "똠" {
		t.Fatalf("got %q", got)
	}
}

func TestCodecEncode(t *testing.T) {
	c := New(EUCKR)
	if got := c.Encode("한글 ─│"); !bytes.Equal(got, euckrSample) {
		t.Fatalf("got % X", got)
	}
	if got := c.Encode("a😀b"); string(got) != "a?b" {
		t.Fatalf("unsupported char: got %q", got)
	}
}

func TestCodecUTF8Passthrough(t *testing.T) {
	c := New("")
	if c.Name() != UTF8 {
		t.Fatalf("name %q", c.Name())
	}
	in := []byte("한글\x1b[0m")
	if got := c.Decode(in); !bytes.Equal(got, in) {
		t.Fatalf("got %q", got)
	}
}

// Many bytes that aren't EUC-KR (binary output, UTF-8 text on an EUC-KR tab)
// overflowed the output buffer, and the Korean after them in the same chunk
// went out as raw bytes.
func TestCodecDecodeAfterManyBadBytes(t *testing.T) {
	c := New(EUCKR)
	in := append(bytes.Repeat([]byte{0xff}, 4096), c.Encode("한글 테스트")...)
	out := c.Decode(in)
	if !bytes.HasSuffix(out, []byte("한글 테스트")) || !utf8.Valid(out) {
		t.Fatalf("tail % x", out[len(out)-16:])
	}
}
