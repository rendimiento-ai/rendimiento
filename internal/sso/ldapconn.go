package sso

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"
)

// A minimal LDAPv3 client (RFC 4511): simple bind, search, StartTLS and
// unbind, one operation at a time. It is all a sign-in needs.

// LDAP operations, application tags.
const (
	ldapBindRequest    = 0x60
	ldapBindResponse   = 0x61
	ldapUnbindRequest  = 0x42
	ldapSearchRequest  = 0x63
	ldapSearchEntry    = 0x64
	ldapSearchDone     = 0x65
	ldapSearchRef      = 0x73
	ldapExtendedReq    = 0x77
	ldapExtendedResp   = 0x78
	ldapStartTLSOID    = "1.3.6.1.4.1.1466.20037"
	ldapNoAttributes   = "1.1"
	ldapScopeBase      = 0
	ldapScopeSubtree   = 2
	ldapNeverDeref     = 0
	ldapSuccess        = 0
	ldapSizeLimit      = 4
	ldapBadCredentials = 49
)

// LDAPError is a result the directory answered that is not success.
type LDAPError struct {
	Code    int
	Message string
}

func (e *LDAPError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("LDAP result %d: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("LDAP result %d", e.Code)
}

// ldapCode is the directory's result code in err, or -1.
func ldapCode(err error) int {
	var le *LDAPError
	if errors.As(err, &le) {
		return le.Code
	}
	return -1
}

// SearchRequest is a search: where, how deep, how many and what.
type SearchRequest struct {
	BaseDN     string
	Scope      int
	SizeLimit  int
	TimeLimit  int // seconds
	Filter     string
	Attributes []string
}

// Entry is one entry a search found. Its attributes are keyed by their
// lower-case name.
type Entry struct {
	DN         string
	Attributes map[string][]string
}

// Values are an attribute's values.
func (e Entry) Values(attr string) []string { return e.Attributes[strings.ToLower(attr)] }

// Value is an attribute's first value, or "".
func (e Entry) Value(attr string) string {
	if v := e.Values(attr); len(v) > 0 {
		return v[0]
	}
	return ""
}

// Conn is what is used of a connection to a directory (tests give their
// own).
type Conn interface {
	StartTLS(*tls.Config) error
	Bind(dn, password string) error
	// Search answers the entries found; when the directory stopped at the
	// size limit, also an *LDAPError with code 4.
	Search(SearchRequest) ([]Entry, error)
	Close() error
}

// DialLDAP connects to address (ldap:// or ldaps://host[:port]).
func DialLDAP(ctx context.Context, address string, tc *tls.Config, timeout time.Duration) (Conn, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	host := u.Host
	if u.Port() == "" {
		port := "389"
		if u.Scheme == "ldaps" {
			port = "636"
		}
		host = net.JoinHostPort(u.Hostname(), port)
	}
	nd := &net.Dialer{Timeout: timeout}
	var c net.Conn
	switch u.Scheme {
	case "ldaps":
		c, err = (&tls.Dialer{NetDialer: nd, Config: tc}).DialContext(ctx, "tcp", host)
	case "ldap":
		c, err = nd.DialContext(ctx, "tcp", host)
	default:
		return nil, fmt.Errorf("%q is not an ldap:// or ldaps:// address", address)
	}
	if err != nil {
		return nil, err
	}
	return newLDAPConn(c, timeout), nil
}

type ldapConn struct {
	mu      sync.Mutex
	c       net.Conn
	r       *bufio.Reader
	id      int64
	timeout time.Duration
	closed  bool
}

func newLDAPConn(c net.Conn, timeout time.Duration) *ldapConn {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &ldapConn{c: c, r: bufio.NewReader(c), timeout: timeout}
}

// send writes one operation and answers its message ID.
func (l *ldapConn) send(op []byte) (int64, error) {
	if l.closed {
		return 0, errors.New("the connection to the directory is closed")
	}
	l.id++
	msg := berSeq(berSequence, berInt(berInteger, l.id), op)
	if err := l.c.SetDeadline(time.Now().Add(l.timeout)); err != nil {
		return 0, err
	}
	_, err := l.c.Write(msg)
	return l.id, err
}

// receive reads the next message for id: its operation.
func (l *ldapConn) receive(id int64) (ber, error) {
	for {
		raw, err := readBER(l.r)
		if err != nil {
			return ber{}, fmt.Errorf("reading the directory's answer: %w", err)
		}
		msg, _, err := berNext(raw)
		if err != nil || msg.tag != berSequence {
			return ber{}, errBER
		}
		parts, err := berChildren(msg.data)
		if err != nil || len(parts) < 2 || parts[0].tag != berInteger {
			return ber{}, errBER
		}
		got, err := parts[0].int()
		if err != nil {
			return ber{}, err
		}
		if got == 0 {
			// A notice of disconnection: the directory is closing.
			res, _ := ldapResult(parts[1])
			l.closed = true
			if res != nil {
				return ber{}, res
			}
			return ber{}, errors.New("the directory closed the connection")
		}
		if got != id {
			continue // the answer to something abandoned
		}
		return parts[1], nil
	}
}

// ldapResult reads an LDAPResult; nil when it is success.
func ldapResult(op ber) (*LDAPError, error) {
	parts, err := berChildren(op.data)
	if err != nil || len(parts) < 3 || parts[0].tag != berEnumerated {
		return nil, errBER
	}
	code, err := parts[0].int()
	if err != nil {
		return nil, err
	}
	if code == ldapSuccess {
		return nil, nil
	}
	return &LDAPError{Code: int(code), Message: string(parts[2].data)}, nil
}

func (l *ldapConn) simple(op []byte, want byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	id, err := l.send(op)
	if err != nil {
		return err
	}
	res, err := l.receive(id)
	if err != nil {
		return err
	}
	if res.tag != want {
		return fmt.Errorf("the directory answered with operation %#x", res.tag)
	}
	le, err := ldapResult(res)
	if err != nil {
		return err
	}
	if le != nil {
		return le
	}
	return nil
}

func (l *ldapConn) Bind(dn, password string) error {
	op := berSeq(ldapBindRequest, berInt(berInteger, 3), berStr(berOctets, dn), berStr(0x80, password))
	return l.simple(op, ldapBindResponse)
}

func (l *ldapConn) StartTLS(tc *tls.Config) error {
	if err := l.simple(berSeq(ldapExtendedReq, berStr(0x80, ldapStartTLSOID)), ldapExtendedResp); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.r.Buffered() > 0 {
		return errors.New("the directory sent more than it should before TLS")
	}
	t := tls.Client(l.c, tc)
	if err := t.SetDeadline(time.Now().Add(l.timeout)); err != nil {
		return err
	}
	if err := t.Handshake(); err != nil {
		return err
	}
	l.c, l.r = t, bufio.NewReader(t)
	return nil
}

func (l *ldapConn) Search(req SearchRequest) ([]Entry, error) {
	filter, err := compileFilter(req.Filter)
	if err != nil {
		return nil, err
	}
	var attrs [][]byte
	for _, a := range req.Attributes {
		attrs = append(attrs, berStr(berOctets, a))
	}
	op := berSeq(ldapSearchRequest,
		berStr(berOctets, req.BaseDN),
		berInt(berEnumerated, int64(req.Scope)),
		berInt(berEnumerated, ldapNeverDeref),
		berInt(berInteger, int64(req.SizeLimit)),
		berInt(berInteger, int64(req.TimeLimit)),
		berBool(false),
		filter,
		berSeq(berSequence, attrs...),
	)
	l.mu.Lock()
	defer l.mu.Unlock()
	id, err := l.send(op)
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for {
		res, err := l.receive(id)
		if err != nil {
			return nil, err
		}
		switch res.tag {
		case ldapSearchEntry:
			e, err := searchEntry(res)
			if err != nil {
				return nil, err
			}
			if req.SizeLimit > 0 && len(entries) >= req.SizeLimit {
				// A directory that ignores the limit: stop reading here.
				return entries, &LDAPError{Code: ldapSizeLimit, Message: "more entries than asked for"}
			}
			entries = append(entries, e)
		case ldapSearchRef:
			// A referral to another directory: not followed.
		case ldapSearchDone:
			le, err := ldapResult(res)
			if err != nil {
				return nil, err
			}
			if le != nil {
				return entries, le
			}
			return entries, nil
		default:
			return nil, fmt.Errorf("the directory answered with operation %#x", res.tag)
		}
	}
}

func searchEntry(op ber) (Entry, error) {
	parts, err := berChildren(op.data)
	if err != nil || len(parts) != 2 || parts[0].tag != berOctets || parts[1].tag != berSequence {
		return Entry{}, errBER
	}
	e := Entry{DN: string(parts[0].data), Attributes: map[string][]string{}}
	attrs, err := berChildren(parts[1].data)
	if err != nil {
		return Entry{}, err
	}
	for _, a := range attrs {
		kv, err := berChildren(a.data)
		if err != nil || len(kv) != 2 || kv[0].tag != berOctets || kv[1].tag != berSet {
			return Entry{}, errBER
		}
		vals, err := berChildren(kv[1].data)
		if err != nil {
			return Entry{}, err
		}
		name := strings.ToLower(string(kv[0].data))
		for _, v := range vals {
			e.Attributes[name] = append(e.Attributes[name], string(v.data))
		}
	}
	return e, nil
}

func (l *ldapConn) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.closed {
		l.closed = true
		l.id++
		_ = l.c.SetDeadline(time.Now().Add(time.Second))
		_, _ = l.c.Write(berSeq(berSequence, berInt(berInteger, l.id), []byte{ldapUnbindRequest, 0}))
	}
	return l.c.Close()
}
