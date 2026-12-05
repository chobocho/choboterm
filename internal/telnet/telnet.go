// Package telnet is the Telnet session: option negotiation and the automatic
// login.
package telnet

import (
	"bytes"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/encoding/korean"

	"choboterm/internal/terminal"
)

// Telnet commands and options (RFC 854, 857, 858, 1073, 1091).
const (
	tnIAC  = 255
	tnDONT = 254
	tnDO   = 253
	tnWONT = 252
	tnWILL = 251
	tnSB   = 250
	tnSE   = 240
	tnNOP  = 241

	optBinary = 0
	optEcho   = 1
	optSGA    = 3
	optTType  = 24
	optNAWS   = 31

	ttypeIS   = 0
	ttypeSEND = 1
)

const terminalType = "XTERM"

type Session struct {
	conn net.Conn
	wmu  sync.Mutex

	// parser state (only touched by Read)
	state  int
	cmd    byte
	sb     []byte
	sbIAC  bool
	pend   []byte
	cols   int
	rows   int
	naws   bool
	binary bool

	// auto-login
	login, pass   string
	sentLogin     bool
	sentPass      bool
	tail          []byte
	loginDeadline time.Time
}

const (
	stData = iota
	stIAC
	stCmd
	stSB
)

// Dial opens a Telnet session. conn is an already connected socket
// (from protocol detection) or nil to dial req.Host:req.Port.
func Dial(req terminal.ConnectRequest, conn net.Conn) (terminal.Session, error) {
	if conn == nil {
		addr := net.JoinHostPort(req.Host, strconv.Itoa(req.Port))
		var err error
		if conn, err = net.DialTimeout("tcp", addr, 10*time.Second); err != nil {
			return nil, fmt.Errorf("Telnet 접속 실패: %w", err)
		}
	}
	return &Session{
		conn:          conn,
		cols:          req.Cols,
		rows:          req.Rows,
		login:         req.Login,
		pass:          req.Pass,
		sentLogin:     req.Login == "",
		sentPass:      req.Pass == "",
		loginDeadline: time.Now().Add(60 * time.Second),
	}, nil
}

func (t *Session) Close() error { return t.conn.Close() }

// KeepAlive sends a Telnet NOP so idle connections aren't dropped by routers
// and a dead connection shows up as a write error.
func (t *Session) KeepAlive() error {
	t.wmu.Lock()
	defer t.wmu.Unlock()
	_ = t.conn.SetWriteDeadline(time.Now().Add(terminal.KeepAliveTimeout))
	_, err := t.conn.Write([]byte{tnIAC, tnNOP})
	_ = t.conn.SetWriteDeadline(time.Time{})
	if err != nil && terminal.IsTimeout(err) {
		err = terminal.ErrNoReply
	}
	return err
}

func (t *Session) rawWrite(p []byte) error {
	t.wmu.Lock()
	defer t.wmu.Unlock()
	_, err := t.conn.Write(p)
	return err
}

// Write escapes IAC bytes and converts a bare CR to CR NUL as NVT requires.
func (t *Session) Write(p []byte) (int, error) {
	t.wmu.Lock()
	binary := t.binary
	t.wmu.Unlock()
	out := make([]byte, 0, len(p)+8)
	for i, b := range p {
		out = append(out, b)
		switch {
		case b == tnIAC:
			out = append(out, tnIAC)
		case b == '\r' && !binary && (i+1 >= len(p) || p[i+1] != '\n'):
			out = append(out, 0)
		}
	}
	return len(p), t.rawWrite(out)
}

func (t *Session) Resize(cols, rows int) error {
	t.wmu.Lock()
	t.cols, t.rows = cols, rows
	naws := t.naws
	t.wmu.Unlock()
	if !naws {
		return nil
	}
	return t.sendNAWS()
}

func (t *Session) setBinary(on bool) {
	t.wmu.Lock()
	t.binary = on
	t.wmu.Unlock()
}

func (t *Session) sendNAWS() error { return t.rawWrite(t.nawsMessage()) }

func (t *Session) nawsMessage() []byte {
	t.wmu.Lock()
	cols, rows := t.cols, t.rows
	t.wmu.Unlock()
	msg := []byte{tnIAC, tnSB, optNAWS}
	for _, v := range []int{cols, rows} {
		hi, lo := byte(v>>8), byte(v)
		msg = append(msg, hi)
		if hi == tnIAC {
			msg = append(msg, tnIAC)
		}
		msg = append(msg, lo)
		if lo == tnIAC {
			msg = append(msg, tnIAC)
		}
	}
	return append(msg, tnIAC, tnSE)
}

// Read returns terminal data with telnet negotiation stripped out.
func (t *Session) Read(p []byte) (int, error) {
	for len(t.pend) == 0 {
		buf := make([]byte, len(p))
		n, err := t.conn.Read(buf)
		if n > 0 {
			t.pend = t.parse(buf[:n])
			t.autoLogin(t.pend)
		}
		if err != nil {
			if len(t.pend) > 0 {
				break
			}
			return 0, err
		}
	}
	n := copy(p, t.pend)
	t.pend = t.pend[n:]
	return n, nil
}

func (t *Session) parse(in []byte) []byte {
	out := make([]byte, 0, len(in))
	for _, b := range in {
		switch t.state {
		case stData:
			if b == tnIAC {
				t.state = stIAC
			} else {
				out = append(out, b)
			}
		case stIAC:
			switch b {
			case tnIAC:
				out = append(out, tnIAC)
				t.state = stData
			case tnDO, tnDONT, tnWILL, tnWONT:
				t.cmd = b
				t.state = stCmd
			case tnSB:
				t.sb = t.sb[:0]
				t.sbIAC = false
				t.state = stSB
			default:
				t.state = stData
			}
		case stCmd:
			t.negotiate(t.cmd, b)
			t.state = stData
		case stSB:
			if t.sbIAC {
				t.sbIAC = false
				if b == tnSE {
					t.subnegotiate(t.sb)
					t.state = stData
					continue
				}
				t.sb = append(t.sb, b)
				t.sbOverflow()
				continue
			}
			if b == tnIAC {
				t.sbIAC = true
				continue
			}
			t.sb = append(t.sb, b)
			t.sbOverflow()
		}
	}
	return out
}

// maxSubnegotiation is far more than any subnegotiation choboterm answers
// (terminal type, window size) carries.
const maxSubnegotiation = 1024

// sbOverflow gives up on a subnegotiation that never ends (IAC SB without
// IAC SE: a broken server, or binary noise holding FF FA). Without it the
// buffer grew without limit and nothing reached the terminal any more.
func (t *Session) sbOverflow() {
	if len(t.sb) > maxSubnegotiation {
		t.sb, t.sbIAC = t.sb[:0], false
		t.state = stData
	}
}

// replyTimeout is how long an answer to the server's negotiation may take to
// leave (a variable for the tests).
var replyTimeout = terminal.KeepAliveTimeout

// reply writes an answer to the server's negotiation. It is written from
// inside Read: a server that sends requests without reading the answers
// filled the socket and held Read, and with it the write lock, for ever, so
// typing, Resize and even KeepAlive (whose own deadline starts after the
// lock) hung too. Such a connection is closed instead; half an answer on
// the wire would garble what follows anyway.
func (t *Session) reply(p []byte) {
	t.wmu.Lock()
	defer t.wmu.Unlock()
	_ = t.conn.SetWriteDeadline(time.Now().Add(replyTimeout))
	_, err := t.conn.Write(p)
	_ = t.conn.SetWriteDeadline(time.Time{})
	if err != nil {
		_ = t.conn.Close()
	}
}

func (t *Session) negotiate(cmd, opt byte) {
	reply := func(c byte) { t.reply([]byte{tnIAC, c, opt}) }
	switch cmd {
	case tnDO:
		switch opt {
		case optNAWS:
			reply(tnWILL)
			t.wmu.Lock()
			t.naws = true
			t.wmu.Unlock()
			t.reply(t.nawsMessage())
		case optTType, optSGA, optBinary:
			reply(tnWILL)
			if opt == optBinary {
				t.setBinary(true)
			}
		default:
			reply(tnWONT)
		}
	case tnDONT:
		if opt == optBinary {
			t.setBinary(false)
		}
		reply(tnWONT)
	case tnWILL:
		switch opt {
		case optEcho, optSGA, optBinary:
			reply(tnDO)
		default:
			reply(tnDONT)
		}
	case tnWONT:
		reply(tnDONT)
	}
}

func (t *Session) subnegotiate(sb []byte) {
	if len(sb) >= 2 && sb[0] == optTType && sb[1] == ttypeSEND {
		msg := append([]byte{tnIAC, tnSB, optTType, ttypeIS}, terminalType...)
		msg = append(msg, tnIAC, tnSE)
		t.reply(msg)
	}
}

// autoLogin answers the first login/password prompts with the dialog values.
func (t *Session) autoLogin(data []byte) {
	if t.sentLogin && t.sentPass {
		return
	}
	if time.Now().After(t.loginDeadline) {
		t.sentLogin, t.sentPass = true, true
		return
	}
	t.tail = append(t.tail, data...)
	if len(t.tail) > 256 {
		t.tail = t.tail[len(t.tail)-256:]
	}
	text := strings.ToLower(strings.TrimRight(string(t.tail), " \t"))

	// The Korean prompts of an EUC-KR server arrive in that encoding; text
	// above is only right for ASCII and UTF-8.
	raw := bytes.TrimRight(t.tail, " \t")
	if !t.sentLogin && (hasPromptSuffix(text, "login:", "username:", "user:", "user name:", "아이디:") || hasRawSuffix(raw, loginPromptsEUCKR)) {
		t.sentLogin = true
		t.tail = t.tail[:0]
		_, _ = t.Write([]byte(t.login + "\r"))
		return
	}
	if !t.sentPass && (hasPromptSuffix(text, "password:", "passwd:", "비밀번호:", "암호:") || hasRawSuffix(raw, passPromptsEUCKR)) {
		t.sentPass = true
		t.tail = t.tail[:0]
		_, _ = t.Write([]byte(t.pass + "\r"))
	}
}

// The Korean prompts as an EUC-KR server sends them.
var (
	loginPromptsEUCKR = euckr("아이디:")
	passPromptsEUCKR  = euckr("비밀번호:", "암호:")
)

func euckr(prompts ...string) [][]byte {
	var out [][]byte
	for _, p := range prompts {
		if b, err := korean.EUCKR.NewEncoder().Bytes([]byte(p)); err == nil {
			out = append(out, b)
		}
	}
	return out
}

func hasRawSuffix(raw []byte, prompts [][]byte) bool {
	for _, p := range prompts {
		if bytes.HasSuffix(raw, p) {
			return true
		}
	}
	return false
}

func hasPromptSuffix(text string, prompts ...string) bool {
	for _, p := range prompts {
		if strings.HasSuffix(text, p) {
			return true
		}
	}
	return false
}
