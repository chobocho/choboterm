package transfer

import (
	"bufio"
	"io"
	"strings"
	"testing"

	"choboterm/internal/codec"
)

// endless is a server that never sends the end of a line.
type endless struct{ sent int }

func (e *endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	e.sent += len(p)
	return len(p), nil
}

// A status line without an end was buffered whole (64 MiB in a test) and
// then became the error message.
func TestSCPLinesAreLimited(t *testing.T) {
	s := &scpFS{names: codec.New("")}
	src := &endless{}
	err := s.readSCPAck(bufio.NewReader(io.MultiReader(strings.NewReader("\x01"), src)))
	if err == nil || len(err.Error()) > scpMaxLine {
		t.Fatalf("error of %d bytes", len(err.Error()))
	}
	if src.sent > 4*scpMaxLine {
		t.Fatalf("read %d bytes of a line without an end", src.sent)
	}

	// Ordinary answers are read as before.
	if err := s.readSCPAck(bufio.NewReader(strings.NewReader("\x00"))); err != nil {
		t.Fatal(err)
	}
	err = s.readSCPAck(bufio.NewReader(strings.NewReader("\x01scp: x: No such file\n")))
	if err == nil || err.Error() != "scp: x: No such file" {
		t.Fatalf("got %v", err)
	}
	// A message cut off by the end of the stream is still shown.
	err = s.readSCPAck(bufio.NewReader(strings.NewReader("\x02denied")))
	if err == nil || err.Error() != "denied" {
		t.Fatalf("got %v", err)
	}
}
