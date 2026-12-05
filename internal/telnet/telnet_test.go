package telnet

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"
)

func newPipeTelnet(login, pass string) (*Session, net.Conn) {
	client, server := net.Pipe()
	return &Session{
		conn:          client,
		cols:          80,
		rows:          24,
		login:         login,
		pass:          pass,
		sentLogin:     login == "",
		sentPass:      pass == "",
		loginDeadline: time.Now().Add(time.Minute),
	}, server
}

// readN reads exactly n bytes from the server side of the pipe.
func readN(t *testing.T, c net.Conn, n int) []byte {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, n)
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatalf("read %d bytes: %v", n, err)
	}
	return buf
}

func TestTelnetNegotiation(t *testing.T) {
	ts, server := newPipeTelnet("", "")
	defer ts.Close()

	go func() {
		_, _ = server.Write([]byte{
			'h', 'i', tnIAC, tnIAC, // data "hi" + escaped 0xFF
			tnIAC, tnDO, optNAWS,
			tnIAC, tnDO, optTType,
			tnIAC, tnSB, optTType, ttypeSEND, tnIAC, tnSE,
			tnIAC, tnWILL, optEcho,
			tnIAC, tnDO, 99, // unknown option
			'!',
		})
	}()

	// Negotiation replies are written synchronously while parsing, so drain them concurrently.
	replies := make(chan []byte, 1)
	go func() {
		want := 3 + 9 + 3 + 4 + len(terminalType) + 2 + 3 + 3
		replies <- readN(t, server, want)
	}()

	got := make([]byte, 0, 8)
	buf := make([]byte, 64)
	for len(got) < 4 {
		n, err := ts.Read(buf)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, buf[:n]...)
	}
	if !bytes.Equal(got, []byte{'h', 'i', 0xFF, '!'}) {
		t.Fatalf("data = %v", got)
	}

	want := []byte{tnIAC, tnWILL, optNAWS, tnIAC, tnSB, optNAWS, 0, 80, 0, 24, tnIAC, tnSE}
	want = append(want, tnIAC, tnWILL, optTType)
	want = append(want, tnIAC, tnSB, optTType, ttypeIS)
	want = append(want, terminalType...)
	want = append(want, tnIAC, tnSE)
	want = append(want, tnIAC, tnDO, optEcho)
	want = append(want, tnIAC, tnWONT, 99)
	if r := <-replies; !bytes.Equal(r, want) {
		t.Fatalf("replies =\n%v\nwant\n%v", r, want)
	}
}

func TestTelnetWriteEscaping(t *testing.T) {
	ts, server := newPipeTelnet("", "")
	defer ts.Close()

	go func() { _, _ = ts.Write([]byte{'a', 0xFF, '\r', 'b', '\r', '\n'}) }()
	got := readN(t, server, 8)
	want := []byte{'a', 0xFF, 0xFF, '\r', 0, 'b', '\r', '\n'}
	if !bytes.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestTelnetAutoLogin(t *testing.T) {
	ts, server := newPipeTelnet("guest", "secret")
	defer ts.Close()

	go func() {
		buf := make([]byte, 64)
		for {
			if _, err := ts.Read(buf); err != nil {
				return
			}
		}
	}()

	_, _ = server.Write([]byte("Welcome\r\nlogin: "))
	if got := readN(t, server, 7); string(got) != "guest\r\x00" {
		t.Fatalf("login reply %q", got)
	}
	_, _ = server.Write([]byte("Password: "))
	if got := readN(t, server, 8); string(got) != "secret\r\x00" {
		t.Fatalf("password reply %q", got)
	}
}

func TestTelnetKeepAliveSendsNOP(t *testing.T) {
	sess, remote := newPipeTelnet("", "")
	defer remote.Close()
	go func() {
		if err := sess.KeepAlive(); err != nil {
			t.Error(err)
		}
	}()
	if got := readN(t, remote, 2); got[0] != tnIAC || got[1] != tnNOP {
		t.Fatalf("got % X, want IAC NOP", got)
	}
}

// IAC SB that never ends kept everything after it (64 MB in a test) and
// passed nothing to the terminal.
func TestTelnetSubnegotiationWithoutEnd(t *testing.T) {
	s := &Session{sentLogin: true, sentPass: true}
	s.parse([]byte{tnIAC, tnSB, optTType})
	out := 0
	for i := 0; i < 64; i++ {
		out += len(s.parse(bytes.Repeat([]byte("A"), 4096)))
	}
	if len(s.sb) > maxSubnegotiation {
		t.Errorf("subnegotiation buffer holds %d bytes", len(s.sb))
	}
	if out < 60*4096 {
		t.Errorf("only %d bytes reached the terminal", out)
	}
}

// The saved password was never sent to an EUC-KR server's Korean prompt:
// the prompt was compared with UTF-8 text only.
func TestTelnetAutoLoginKoreanPromptInEUCKR(t *testing.T) {
	for _, c := range []struct{ name, prompt string }{
		{"UTF-8", "비밀번호: "},
		{"EUC-KR", string(euckr("비밀번호: ")[0])},
		{"EUC-KR 암호", "\r\n" + string(euckr("암호:")[0])},
	} {
		a, b := net.Pipe()
		got := make(chan string, 1)
		go func() {
			buf := make([]byte, 64)
			n, _ := b.Read(buf)
			got <- string(buf[:n])
		}()
		s := &Session{conn: a, pass: "secret", sentLogin: true, loginDeadline: time.Now().Add(time.Minute)}
		s.autoLogin(s.parse([]byte(c.prompt)))
		select {
		case sent := <-got:
			if sent != "secret\r\x00" { // Telnet sends CR as CR NUL
				t.Errorf("%s: sent %q", c.name, sent)
			}
		case <-time.After(2 * time.Second):
			t.Errorf("%s: the password was not sent", c.name)
		}
		a.Close()
		b.Close()
	}
}

// A server that sends option requests and never reads the answers held Read
// in its reply for ever, and with it everything that writes: even KeepAlive,
// whose deadline only starts once it has the write lock.
func TestTelnetServerThatNeverReadsReplies(t *testing.T) {
	orig := replyTimeout
	replyTimeout = 200 * time.Millisecond
	defer func() { replyTimeout = orig }()

	ts, server := newPipeTelnet("", "")
	defer server.Close()
	go func() { _, _ = server.Write([]byte{tnIAC, tnDO, 99, tnIAC, tnDO, 98}) }() // never reads

	read := make(chan error, 1)
	go func() {
		_, err := ts.Read(make([]byte, 64))
		read <- err
	}()
	time.Sleep(50 * time.Millisecond) // Read is in its first reply now
	alive := make(chan error, 1)
	go func() { alive <- ts.KeepAlive() }()
	for name, c := range map[string]chan error{"Read": read, "KeepAlive": alive} {
		select {
		case err := <-c:
			if err == nil {
				t.Errorf("%s succeeded on a server that reads nothing", name)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s still blocked", name)
		}
	}
}
