package sso

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// LDAP search filters as text (RFC 4515), compiled to what goes on the
// wire (RFC 4511 4.5.1.7), and distinguished names (RFC 4514).

// Filter choices, context-specific tags.
const (
	filterAnd        = 0xa0
	filterOr         = 0xa1
	filterNot        = 0xa2
	filterEquality   = 0xa3
	filterSubstrings = 0xa4
	filterGreater    = 0xa5
	filterLess       = 0xa6
	filterPresent    = 0x87
	filterApprox     = 0xa8
	filterExtensible = 0xa9
)

// EscapeFilter makes what a person typed a literal value in a filter: no
// *, (, ), \ or control byte can change what is searched.
func EscapeFilter(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '*' || c == '(' || c == ')' || c == '\\' || c < 0x20 || c >= 0x7f {
			fmt.Fprintf(&b, "\\%02x", c)
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// compileFilter turns a filter's text into BER.
func compileFilter(f string) ([]byte, error) {
	f = strings.TrimSpace(f)
	if f == "" {
		return nil, errors.New("the filter is empty")
	}
	if f[0] != '(' {
		f = "(" + f + ")"
	}
	out, rest, err := parseFilter(f, 0)
	if err != nil {
		return nil, err
	}
	if rest != "" {
		return nil, fmt.Errorf("something follows the filter: %q", rest)
	}
	return out, nil
}

func parseFilter(s string, depth int) ([]byte, string, error) {
	if depth > 32 {
		return nil, "", errors.New("the filter nests too deep")
	}
	if s == "" || s[0] != '(' {
		return nil, "", errors.New("a filter starts with (")
	}
	s = s[1:]
	if s == "" {
		return nil, "", errors.New("the filter ends too soon")
	}
	switch s[0] {
	case '&', '|':
		tag := byte(filterAnd)
		if s[0] == '|' {
			tag = filterOr
		}
		s = s[1:]
		var parts [][]byte
		for s != "" && s[0] == '(' {
			p, rest, err := parseFilter(s, depth+1)
			if err != nil {
				return nil, "", err
			}
			parts, s = append(parts, p), rest
		}
		if len(parts) == 0 {
			return nil, "", errors.New("(& or (| needs at least one filter inside")
		}
		if s == "" || s[0] != ')' {
			return nil, "", errors.New("a ) is missing")
		}
		return berSeq(tag, parts...), s[1:], nil
	case '!':
		p, rest, err := parseFilter(s[1:], depth+1)
		if err != nil {
			return nil, "", err
		}
		if rest == "" || rest[0] != ')' {
			return nil, "", errors.New("a ) is missing")
		}
		return berSeq(filterNot, p), rest[1:], nil
	}
	end := strings.IndexByte(s, ')')
	if end < 0 {
		return nil, "", errors.New("a ) is missing")
	}
	item, err := filterItem(s[:end])
	if err != nil {
		return nil, "", err
	}
	return item, s[end+1:], nil
}

func filterItem(s string) ([]byte, error) {
	eq := strings.IndexByte(s, '=')
	if eq <= 0 {
		return nil, fmt.Errorf("%q is not attribute=value", s)
	}
	attr, raw := s[:eq], s[eq+1:]
	op := byte(0)
	switch attr[len(attr)-1] {
	case '~':
		op = filterApprox
	case '>':
		op = filterGreater
	case '<':
		op = filterLess
	case ':':
		op = filterExtensible
	}
	if op != 0 {
		attr = attr[:len(attr)-1]
	}
	if op == filterExtensible {
		return extensibleItem(attr, raw)
	}
	if !attrDescription(attr) {
		return nil, fmt.Errorf("%q is not an attribute", attr)
	}
	if op != 0 {
		v, err := unescapeFilter(raw)
		if err != nil {
			return nil, err
		}
		return berSeq(op, berStr(berOctets, attr), berStr(berOctets, v)), nil
	}
	if raw == "*" {
		return berStr(filterPresent, attr), nil
	}
	if !strings.Contains(raw, "*") {
		v, err := unescapeFilter(raw)
		if err != nil {
			return nil, err
		}
		return berSeq(filterEquality, berStr(berOctets, attr), berStr(berOctets, v)), nil
	}
	pieces := strings.Split(raw, "*")
	var subs [][]byte
	for i, p := range pieces {
		if p == "" {
			if i != 0 && i != len(pieces)-1 {
				return nil, fmt.Errorf("%q has ** in it", s)
			}
			continue
		}
		v, err := unescapeFilter(p)
		if err != nil {
			return nil, err
		}
		tag := byte(0x81) // any
		if i == 0 {
			tag = 0x80 // initial
		} else if i == len(pieces)-1 {
			tag = 0x82 // final
		}
		subs = append(subs, berStr(tag, v))
	}
	return berSeq(filterSubstrings, berStr(berOctets, attr), berSeq(berSequence, subs...)), nil
}

// extensibleItem reads attr[:dn][:rule]:=value or [:dn]:rule:=value, like
// Active Directory's (memberOf:1.2.840.113556.1.4.1941:=cn=...).
func extensibleItem(left, raw string) ([]byte, error) {
	parts := strings.Split(left, ":")
	attr, rule, dn := parts[0], "", false
	for _, p := range parts[1:] {
		switch {
		case strings.EqualFold(p, "dn") && !dn && rule == "":
			dn = true
		case rule == "" && p != "":
			rule = p
		default:
			return nil, fmt.Errorf("%q is not a filter item", left+":="+raw)
		}
	}
	if attr == "" && rule == "" {
		return nil, fmt.Errorf("%q names neither an attribute nor a rule", left+":=")
	}
	if attr != "" && !attrDescription(attr) {
		return nil, fmt.Errorf("%q is not an attribute", attr)
	}
	v, err := unescapeFilter(raw)
	if err != nil {
		return nil, err
	}
	var content [][]byte
	if rule != "" {
		content = append(content, berStr(0x81, rule))
	}
	if attr != "" {
		content = append(content, berStr(0x82, attr))
	}
	content = append(content, berStr(0x83, v))
	if dn {
		content = append(content, []byte{0x84, 1, 0xff})
	}
	return berSeq(filterExtensible, content...), nil
}

// attrDescription: a name or OID with options (cn, 2.5.4.3, cn;lang-es).
func attrDescription(a string) bool {
	if a == "" {
		return false
	}
	for _, c := range a {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == ';' || c == '_') {
			return false
		}
	}
	return true
}

// unescapeFilter reads a value's \XX escapes. A bare ( ) or * is an error
// (they are written \28 \29 \2a).
func unescapeFilter(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '(', ')', '*':
			return "", fmt.Errorf("%q has a %c that is not escaped", s, c)
		case '\\':
			if i+2 >= len(s) {
				return "", fmt.Errorf("%q ends in a \\", s)
			}
			n, err := strconv.ParseUint(s[i+1:i+3], 16, 8)
			if err != nil {
				return "", fmt.Errorf("%q has a \\ that is not followed by two hex digits", s)
			}
			b.WriteByte(byte(n))
			i += 2
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), nil
}

// rdn is one attribute=value of a DN's component.
type rdn struct{ Type, Value string }

// parseDN reads a distinguished name into its components, the first one
// first (cn=admins,ou=groups,dc=example,dc=lan: cn=admins first).
func parseDN(s string) ([][]rdn, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	var out [][]rdn
	var cur []rdn
	i := 0
	for {
		// The attribute's type.
		eq := strings.IndexByte(s[i:], '=')
		if eq < 0 {
			return nil, fmt.Errorf("%q is not a DN", s)
		}
		typ := strings.TrimSpace(s[i : i+eq])
		if !attrDescription(typ) {
			return nil, fmt.Errorf("%q is not a DN", s)
		}
		i += eq + 1
		for i < len(s) && s[i] == ' ' {
			i++
		}
		// Its value, up to an unescaped , ; + or the end.
		var v strings.Builder
		trail := 0 // unescaped spaces at the end, dropped
		switch {
		case i < len(s) && s[i] == '"':
			i++
			for i < len(s) && s[i] != '"' {
				if s[i] == '\\' && i+1 < len(s) {
					i++
				}
				v.WriteByte(s[i])
				i++
			}
			if i >= len(s) {
				return nil, fmt.Errorf("%q has an unclosed quote", s)
			}
			i++
			for i < len(s) && s[i] == ' ' {
				i++
			}
		default:
			for i < len(s) && s[i] != ',' && s[i] != ';' && s[i] != '+' {
				c := s[i]
				if c == '\\' {
					if i+1 >= len(s) {
						return nil, fmt.Errorf("%q ends in a \\", s)
					}
					if n, err := strconv.ParseUint(safeSlice(s, i+1, i+3), 16, 8); err == nil {
						v.WriteByte(byte(n))
						i += 3
					} else {
						v.WriteByte(s[i+1])
						i += 2
					}
					trail = 0
					continue
				}
				if c == ' ' {
					trail++
				} else {
					trail = 0
				}
				v.WriteByte(c)
				i++
			}
		}
		val := v.String()
		val = val[:len(val)-trail]
		cur = append(cur, rdn{Type: typ, Value: val})
		if i >= len(s) {
			out = append(out, cur)
			return out, nil
		}
		sep := s[i]
		if sep != ',' && sep != ';' && sep != '+' {
			return nil, fmt.Errorf("%q is not a DN", s)
		}
		i++
		if sep != '+' {
			out, cur = append(out, cur), nil
		}
		if strings.TrimSpace(s[i:]) == "" {
			return nil, fmt.Errorf("%q ends in a separator", s)
		}
		for i < len(s) && s[i] == ' ' {
			i++
		}
	}
}

func safeSlice(s string, from, to int) string {
	if to > len(s) {
		return ""
	}
	return s[from:to]
}
