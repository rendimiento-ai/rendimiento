package sso

import (
	"bufio"
	"errors"
	"fmt"
	"io"
)

// The little of BER (X.690) that LDAP needs: definite lengths, tags below
// 31, integers, strings, booleans and sequences. Only the standard library:
// the platform adds no dependency for a sign-in.

const (
	berBoolean    = 0x01
	berInteger    = 0x02
	berOctets     = 0x04
	berEnumerated = 0x0a
	berSequence   = 0x30
	berSet        = 0x31

	// An LDAP message may be this long at most (a search answer with a few
	// attributes is far smaller).
	berMax = 4 << 20
)

// ber is one decoded element: its tag and its content.
type ber struct {
	tag  byte
	data []byte
}

func (t ber) constructed() bool { return t.tag&0x20 != 0 }

func berLength(n int) []byte {
	switch {
	case n < 0x80:
		return []byte{byte(n)}
	case n <= 0xff:
		return []byte{0x81, byte(n)}
	case n <= 0xffff:
		return []byte{0x82, byte(n >> 8), byte(n)}
	case n <= 0xffffff:
		return []byte{0x83, byte(n >> 16), byte(n >> 8), byte(n)}
	}
	return []byte{0x84, byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)}
}

// berTLV is an element with that tag and content.
func berTLV(tag byte, content []byte) []byte {
	out := append([]byte{tag}, berLength(len(content))...)
	return append(out, content...)
}

func berSeq(tag byte, parts ...[]byte) []byte {
	var content []byte
	for _, p := range parts {
		content = append(content, p...)
	}
	return berTLV(tag, content)
}

func berStr(tag byte, s string) []byte { return berTLV(tag, []byte(s)) }

func berInt(tag byte, v int64) []byte {
	// Two's complement, the fewest bytes that keep the sign.
	b := []byte{byte(v)}
	for x := v >> 8; !(x == 0 && b[0]&0x80 == 0) && !(x == -1 && b[0]&0x80 != 0); x >>= 8 {
		b = append([]byte{byte(x)}, b...)
	}
	return berTLV(tag, b)
}

func berBool(v bool) []byte {
	if v {
		return []byte{berBoolean, 1, 0xff}
	}
	return []byte{berBoolean, 1, 0}
}

var errBER = errors.New("the directory's answer cannot be read (BER)")

// berNext reads the first element of b and answers what follows it.
func berNext(b []byte) (ber, []byte, error) {
	if len(b) < 2 {
		return ber{}, nil, errBER
	}
	tag := b[0]
	if tag&0x1f == 0x1f {
		return ber{}, nil, errBER // tags of more than one byte: not in LDAP
	}
	n, i := int(b[1]), 2
	if n&0x80 != 0 {
		k := n & 0x7f
		if k == 0 || k > 4 || len(b) < 2+k {
			return ber{}, nil, errBER // indefinite or too long
		}
		n = 0
		for _, c := range b[2 : 2+k] {
			n = n<<8 | int(c)
		}
		i += k
	}
	if n < 0 || n > len(b)-i {
		return ber{}, nil, errBER
	}
	return ber{tag: tag, data: b[i : i+n]}, b[i+n:], nil
}

// berChildren decodes the elements in a constructed element's content.
func berChildren(b []byte) ([]ber, error) {
	var out []ber
	for len(b) > 0 {
		t, rest, err := berNext(b)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
		b = rest
	}
	return out, nil
}

func (t ber) int() (int64, error) {
	if len(t.data) == 0 || len(t.data) > 8 {
		return 0, errBER
	}
	v := int64(int8(t.data[0]))
	for _, c := range t.data[1:] {
		v = v<<8 | int64(c)
	}
	return v, nil
}

// readBER reads one whole element from r: tag, length and content.
func readBER(r *bufio.Reader) ([]byte, error) {
	head := make([]byte, 2, 6)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, err
	}
	n := int(head[1])
	if n&0x80 != 0 {
		k := n & 0x7f
		if k == 0 || k > 4 {
			return nil, errBER
		}
		more := make([]byte, k)
		if _, err := io.ReadFull(r, more); err != nil {
			return nil, err
		}
		head = append(head, more...)
		n = 0
		for _, c := range more {
			n = n<<8 | int(c)
		}
	}
	if n < 0 || n > berMax {
		return nil, fmt.Errorf("the directory sent an answer of %d bytes, more than this platform reads", n)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return append(head, body...), nil
}
