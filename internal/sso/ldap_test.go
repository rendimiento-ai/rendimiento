package sso

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

// filterText turns a compiled filter back into text, to check compileFilter.
func filterText(b []byte) (string, error) {
	t, rest, err := berNext(b)
	if err != nil || len(rest) > 0 {
		return "", errBER
	}
	switch t.tag {
	case filterAnd, filterOr, filterNot:
		kids, err := berChildren(t.data)
		if err != nil {
			return "", err
		}
		op := map[byte]string{filterAnd: "&", filterOr: "|", filterNot: "!"}[t.tag]
		out := "(" + op
		for _, k := range kids {
			s, err := filterText(berTLV(k.tag, k.data))
			if err != nil {
				return "", err
			}
			out += s
		}
		return out + ")", nil
	case filterPresent:
		return "(" + string(t.data) + "=*)", nil
	case filterEquality, filterApprox, filterGreater, filterLess:
		kv, err := berChildren(t.data)
		if err != nil || len(kv) != 2 {
			return "", errBER
		}
		op := map[byte]string{filterEquality: "=", filterApprox: "~=", filterGreater: ">=", filterLess: "<="}[t.tag]
		return "(" + string(kv[0].data) + op + EscapeFilter(string(kv[1].data)) + ")", nil
	case filterSubstrings:
		kv, err := berChildren(t.data)
		if err != nil || len(kv) != 2 {
			return "", errBER
		}
		subs, _ := berChildren(kv[1].data)
		v := ""
		for _, s := range subs {
			if s.tag != 0x80 {
				v += "*"
			}
			v += EscapeFilter(string(s.data))
		}
		if len(subs) > 0 && subs[len(subs)-1].tag != 0x82 {
			v += "*"
		}
		return "(" + string(kv[0].data) + "=" + v + ")", nil
	case filterExtensible:
		kids, _ := berChildren(t.data)
		var attr, rule, val string
		dn := false
		for _, k := range kids {
			switch k.tag {
			case 0x81:
				rule = string(k.data)
			case 0x82:
				attr = string(k.data)
			case 0x83:
				val = string(k.data)
			case 0x84:
				dn = true
			}
		}
		out := "(" + attr
		if dn {
			out += ":dn"
		}
		if rule != "" {
			out += ":" + rule
		}
		return out + ":=" + EscapeFilter(val) + ")", nil
	}
	return "", fmt.Errorf("tag %#x", t.tag)
}

func TestFilters(t *testing.T) {
	same := []string{
		"(uid=ana)",
		"(&(objectClass=person)(uid=ana))",
		"(|(member=cn=ana,ou=people,dc=example,dc=lan)(memberUid=ana))",
		"(!(uid=ana))",
		"(cn=*)",
		"(cn=an*)",
		"(cn=*na)",
		"(cn=a*n*a)",
		"(uidNumber>=1000)",
		"(memberOf:1.2.840.113556.1.4.1941:=cn=admins,dc=example,dc=lan)",
		"(cn:dn:2.5.13.5:=ana)",
		"(uid=ana\\2a\\28\\29\\5c)",
	}
	for _, f := range same {
		b, err := compileFilter(f)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		back, err := filterText(b)
		if err != nil || back != f {
			t.Errorf("%s came back as %s (%v)", f, back, err)
		}
	}
	if b, _ := compileFilter("uid=ana"); b == nil {
		t.Error("a filter without parentheses was not read")
	}
	for _, bad := range []string{"", "(uid=ana", "(uid=ana))", "(&)", "(=ana)", "(uid=a(b)", "(uid=a**b)", "(uid=\\zz)", "(uid=a\\)", "(u d=a)", "(:=a)"} {
		if _, err := compileFilter(bad); err == nil {
			t.Errorf("%q compiled", bad)
		}
	}
}

func TestEscapeFilter(t *testing.T) {
	if got := EscapeFilter("a*(b)\\\x00ñ"); got != `a\2a\28b\29\5c\00\c3\b1` {
		t.Fatalf("got %s", got)
	}
	// What a person types can never widen a search.
	f := strings.ReplaceAll(defaultUserFilter, "{user}", EscapeFilter("*)(uid=*"))
	b, err := compileFilter(f)
	if err != nil {
		t.Fatal(err)
	}
	if back, _ := filterText(b); back != `(uid=\2a\29\28uid=\2a)` {
		t.Fatalf("got %s", back)
	}
}

func TestParseDN(t *testing.T) {
	d, err := parseDN(`cn=Admins de Casa + uid=x, ou=groups,dc=example ,dc=lan`)
	if err != nil {
		t.Fatal(err)
	}
	if len(d) != 4 || len(d[0]) != 2 || d[0][0].Value != "Admins de Casa" || d[0][1].Type != "uid" || d[2][0].Value != "example" {
		t.Fatalf("%+v", d)
	}
	d, err = parseDN(`cn=Lopez\, Ana,ou=people,dc=example,dc=lan`)
	if err != nil || d[0][0].Value != "Lopez, Ana" {
		t.Fatalf("%+v %v", d, err)
	}
	d, err = parseDN(`cn="Lopez, Ana",dc=lan`)
	if err != nil || d[0][0].Value != "Lopez, Ana" {
		t.Fatalf("%+v %v", d, err)
	}
	d, err = parseDN(`cn=caf\c3\a9,dc=lan`)
	if err != nil || d[0][0].Value != "café" {
		t.Fatalf("%+v %v", d, err)
	}
	if firstValue("cn=casa-admins,ou=groups,dc=example,dc=lan", "CN") != "casa-admins" {
		t.Error("firstValue")
	}
	for _, bad := range []string{"cn", "cn=a,", "=a", "cn=a\\", `cn="a`} {
		if _, err := parseDN(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestBERIntegers(t *testing.T) {
	for _, v := range []int64{0, 1, 127, 128, 255, 256, 65535, 1 << 31, -1, -128, -129} {
		b := berInt(berInteger, v)
		el, _, err := berNext(b)
		if err != nil {
			t.Fatal(err)
		}
		got, err := el.int()
		if err != nil || got != v {
			t.Errorf("%d came back as %d (%v)", v, got, err)
		}
	}
	long := berStr(berOctets, strings.Repeat("x", 70000))
	el, _, err := berNext(long)
	if err != nil || len(el.data) != 70000 {
		t.Fatal("a long string")
	}
	if _, _, err := berNext([]byte{0x04, 0x85, 1, 1, 1, 1, 1}); err == nil {
		t.Error("a five-byte length passed")
	}
	if _, _, err := berNext([]byte{0x04, 0x05, 1}); err == nil {
		t.Error("a short element passed")
	}
}

// directory is an LDAP server in a test: entries, passwords, and what it
// was asked.
type directory struct {
	entries   []Entry
	passwords map[string]string // DN -> password
	binds     []string
	filters   []string
	ignoreLim bool
}

func (d *directory) serve(t *testing.T, c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	bound := ""
	for {
		raw, err := readBER(r)
		if err != nil {
			return
		}
		msg, _, _ := berNext(raw)
		parts, _ := berChildren(msg.data)
		id, _ := parts[0].int()
		op := parts[1]
		reply := func(tag byte, content ...[]byte) {
			c.Write(berSeq(berSequence, berInt(berInteger, id), berSeq(tag, content...)))
		}
		result := func(tag byte, code int, msg string) {
			reply(tag, berInt(berEnumerated, int64(code)), berStr(berOctets, ""), berStr(berOctets, msg))
		}
		switch op.tag {
		case ldapBindRequest:
			f, _ := berChildren(op.data)
			dn, pw := string(f[1].data), string(f[2].data)
			d.binds = append(d.binds, dn)
			if want, ok := d.passwords[strings.ToLower(dn)]; ok && pw != "" && want == pw {
				bound = dn
				result(ldapBindResponse, 0, "")
			} else {
				result(ldapBindResponse, ldapBadCredentials, "invalid credentials")
			}
		case ldapSearchRequest:
			f, _ := berChildren(op.data)
			base := strings.ToLower(string(f[0].data))
			scope, _ := f[1].int()
			limit, _ := f[3].int()
			ft, _ := filterText(berTLV(f[6].tag, f[6].data))
			d.filters = append(d.filters, ft)
			if bound == "" {
				result(ldapSearchDone, 50, "insufficient access")
				continue
			}
			func() {
				n := 0
				for _, e := range d.entries {
					if !strings.HasSuffix(strings.ToLower(e.DN), base) || scope == ldapScopeBase && strings.ToLower(e.DN) != base || !match(f[6], e) {
						continue
					}
					if !d.ignoreLim && limit > 0 && int64(n) >= limit {
						result(ldapSearchDone, ldapSizeLimit, "size limit")
						return
					}
					var attrs [][]byte
					for k, vs := range e.Attributes {
						var vals [][]byte
						for _, v := range vs {
							vals = append(vals, berStr(berOctets, v))
						}
						attrs = append(attrs, berSeq(berSequence, berStr(berOctets, k), berSeq(berSet, vals...)))
					}
					reply(ldapSearchEntry, berStr(berOctets, e.DN), berSeq(berSequence, attrs...))
					n++
				}
				result(ldapSearchDone, 0, "")
			}()
		case ldapExtendedReq:
			result(ldapExtendedResp, 2, "StartTLS is not offered here")
		case ldapUnbindRequest:
			return
		}
	}
}

// match is enough filter matching for the tests: and, or, not, equality
// and presence, without regard to case.
func match(f ber, e Entry) bool {
	switch f.tag {
	case filterAnd, filterOr:
		kids, _ := berChildren(f.data)
		for _, k := range kids {
			m := match(k, e)
			if f.tag == filterOr && m {
				return true
			}
			if f.tag == filterAnd && !m {
				return false
			}
		}
		return f.tag == filterAnd
	case filterNot:
		k, _, _ := berNext(f.data)
		return !match(k, e)
	case filterPresent:
		return len(e.Values(string(f.data))) > 0
	case filterEquality:
		kv, _ := berChildren(f.data)
		for _, v := range e.Values(string(kv[0].data)) {
			if strings.EqualFold(v, string(kv[1].data)) {
				return true
			}
		}
	}
	return false
}

func entry(dn string, attrs ...string) Entry {
	e := Entry{DN: dn, Attributes: map[string][]string{}}
	for i := 0; i+1 < len(attrs); i += 2 {
		k := strings.ToLower(attrs[i])
		e.Attributes[k] = append(e.Attributes[k], attrs[i+1])
	}
	return e
}

func testDirectory() *directory {
	return &directory{
		entries: []Entry{
			entry("uid=ana,ou=people,dc=example,dc=lan", "objectClass", "person", "uid", "ana", "cn", "Ana López", "mail", "ana@example.lan",
				"memberOf", "cn=casa-admins,ou=groups,dc=example,dc=lan", "memberOf", "cn=familia,ou=groups,dc=example,dc=lan"),
			entry("uid=beto,ou=people,dc=example,dc=lan", "objectClass", "person", "uid", "beto", "cn", "Beto"),
			entry("uid=gemelo,ou=people,dc=example,dc=lan", "objectClass", "person", "uid", "gemelo"),
			entry("uid=gemelo,ou=otros,dc=example,dc=lan", "objectClass", "person", "uid", "gemelo"),
			entry("cn=familia,ou=groups,dc=example,dc=lan", "objectClass", "groupOfNames", "cn", "familia", "member", "uid=beto,ou=people,dc=example,dc=lan"),
			entry("cn=lectores,ou=groups,dc=example,dc=lan", "objectClass", "posixGroup", "cn", "lectores", "memberUid", "beto"),
		},
		passwords: map[string]string{
			"cn=rendimiento,dc=example,dc=lan":     "servicio",
			"uid=ana,ou=people,dc=example,dc=lan":  "clave-de-ana",
			"uid=beto,ou=people,dc=example,dc=lan": "clave-de-beto",
		},
	}
}

func (d *directory) dialer(t *testing.T) *Directory {
	return &Directory{Timeout: 5 * time.Second, Dial: func(ctx context.Context, address string, tc *tls.Config) (Conn, error) {
		if address != "ldap://ldap.example.lan" {
			return nil, errors.New("wrong address " + address)
		}
		client, server := net.Pipe()
		go d.serve(t, server)
		return newLDAPConn(client, 5*time.Second), nil
	}}
}

var testLDAP = LDAPConfig{URL: "ldap://ldap.example.lan", BindDN: "cn=rendimiento,dc=example,dc=lan", BaseDN: "dc=example,dc=lan"}

func TestLDAPSignIn(t *testing.T) {
	dir := testDirectory()
	d := dir.dialer(t)
	ctx := context.Background()
	p, err := d.SignIn(ctx, testLDAP, "servicio", "Ana", "clave-de-ana")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "uid=ana,ou=people,dc=example,dc=lan" || p.Username != "ana" || p.Name != "Ana López" || p.Email != "ana@example.lan" {
		t.Fatalf("%+v", p)
	}
	if strings.Join(p.Groups, ",") != "casa-admins,familia" {
		t.Fatalf("groups: %v", p.Groups)
	}
	if RoleFor(p.Groups, []GroupRole{{"Casa-Admins", RoleAdmin}}) != RoleAdmin {
		t.Fatal("the group gave no role")
	}
	// The search was made as the service, the password checked as Ana, and
	// the groups read as the service again.
	if strings.Join(dir.binds, " | ") != "cn=rendimiento,dc=example,dc=lan | uid=ana,ou=people,dc=example,dc=lan | cn=rendimiento,dc=example,dc=lan" {
		t.Fatalf("binds: %v", dir.binds)
	}
}

func TestLDAPGroupSearch(t *testing.T) {
	dir := testDirectory()
	c := testLDAP
	c.GroupBaseDN = "ou=groups,dc=example,dc=lan"
	p, err := dir.dialer(t).SignIn(context.Background(), c, "servicio", "beto", "clave-de-beto")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.Groups, ",") != "familia,lectores" {
		t.Fatalf("groups: %v (filters %v)", p.Groups, dir.filters)
	}
}

func TestLDAPRefuses(t *testing.T) {
	ctx := context.Background()
	for name, try := range map[string][2]string{
		"wrong password":     {"ana", "otra"},
		"empty password":     {"ana", ""},
		"nobody":             {"nadie", "x"},
		"two entries":        {"gemelo", "x"},
		"a star":             {"*", "clave-de-ana"},
		"a filter in a name": {"ana)(uid=*", "clave-de-ana"},
		"empty name":         {" ", "x"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := testDirectory()
			_, err := dir.dialer(t).SignIn(ctx, testLDAP, "servicio", try[0], try[1])
			if !errors.Is(err, ErrBadCredentials) {
				t.Fatalf("got %v", err)
			}
			if try[1] == "" && len(dir.binds) > 0 {
				t.Fatal("an empty password reached the directory")
			}
		})
	}
	// A directory that ignores the size limit still finds no one person.
	dir := testDirectory()
	dir.ignoreLim = true
	if _, err := dir.dialer(t).SignIn(ctx, testLDAP, "servicio", "gemelo", "x"); !errors.Is(err, ErrBadCredentials) {
		t.Fatalf("got %v", err)
	}
	// A wrong service password is the platform's problem, not the person's.
	if _, err := testDirectory().dialer(t).SignIn(ctx, testLDAP, "otra", "ana", "clave-de-ana"); err == nil || errors.Is(err, ErrBadCredentials) {
		t.Fatalf("got %v", err)
	}
}

func TestLDAPCheckAndStartTLS(t *testing.T) {
	ctx := context.Background()
	if err := testDirectory().dialer(t).Check(ctx, testLDAP, "servicio"); err != nil {
		t.Fatal(err)
	}
	if err := testDirectory().dialer(t).Check(ctx, testLDAP, "otra"); err == nil {
		t.Fatal("a wrong service password passed the check")
	}
	c := testLDAP
	c.StartTLS = true
	if err := testDirectory().dialer(t).Check(ctx, c, "servicio"); err == nil || !strings.Contains(err.Error(), "TLS") {
		t.Fatalf("got %v", err)
	}
}

func TestLDAPConfig(t *testing.T) {
	ok := map[string]bool{"ldaps://ldap.example.com": false, "ldap://ldap.example.com": true, "ldap://openldap.ldap.svc": false, "ldap://192.168.1.5:389": false}
	for u, tls := range ok {
		if _, err := NormalizeLDAPURL(u, tls); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
	for _, bad := range []string{"", "ldap://ldap.example.com", "http://ldap.example.com", "ldaps://ldap.example.com/dc=x", "ldap://u@ldap.example.lan"} {
		if _, err := NormalizeLDAPURL(bad, false); err == nil {
			t.Errorf("%q passed", bad)
		}
	}
	if _, err := NormalizeLDAPURL("ldaps://ldap.example.com", true); err == nil {
		t.Error("ldaps with StartTLS passed")
	}
	if err := CheckLDAP(testLDAP); err != nil {
		t.Fatal(err)
	}
	for _, c := range []LDAPConfig{
		{BaseDN: ""},
		{BaseDN: "not a dn"},
		{BaseDN: "dc=lan", UserFilter: "(uid=ana)"},
		{BaseDN: "dc=lan", UserFilter: "(uid={user}"},
		{BaseDN: "dc=lan", GroupFilter: "(member={dn}"},
		{BaseDN: "dc=lan", CACert: "not pem"},
	} {
		if CheckLDAP(c) == nil {
			t.Errorf("%+v passed", c)
		}
	}
}

func TestLimite(t *testing.T) {
	now := time.Unix(1000, 0)
	l := &Limite{Max: 3, Window: time.Minute, Now: func() time.Time { return now }}
	for i := 0; i < 3; i++ {
		if l.Wait("1.2.3.4") != 0 {
			t.Fatalf("waiting after %d tries", i)
		}
		l.Fail("1.2.3.4")
	}
	if l.Wait("1.2.3.4") == 0 {
		t.Fatal("a fourth try right away")
	}
	if l.Wait("5.6.7.8") != 0 {
		t.Fatal("another address waits")
	}
	now = now.Add(61 * time.Second)
	if l.Wait("1.2.3.4") != 0 {
		t.Fatal("still waiting after the window")
	}
	l.Fail("1.2.3.4")
	l.Forget("1.2.3.4")
	if l.Wait("1.2.3.4") != 0 {
		t.Fatal("waiting after Forget")
	}
}

func TestRolesAndNames(t *testing.T) {
	if RoleFor([]string{"x"}, []GroupRole{{"y", RoleAdmin}}) != "" {
		t.Error("a role from no group")
	}
	if RoleFor([]string{"a", "b"}, []GroupRole{{"a", RoleGuest}, {"b", RoleCollaborator}}) != RoleCollaborator {
		t.Error("not the most trusted role")
	}
	if _, err := CheckRoles([]GroupRole{{"a", "owner"}}); err == nil {
		t.Error("an unknown role passed")
	}
	if _, err := CheckRoles([]GroupRole{{"a", RoleGuest}, {"A", RoleAdmin}}); err == nil {
		t.Error("a group twice passed")
	}
	for in, want := range map[string]string{"Ana López": "ana.lpez", "ana@example.com": "ana", "--x": "x", "ñ": "", "j.doe_2": "j.doe_2"} {
		if got := Username(in); got != want {
			t.Errorf("Username(%q) = %q, want %q", in, got, want)
		}
	}
	if Domain("", "https://SSO.example.com/realms/casa") != "sso.example.com" || Domain("casa.example.lan", "") != "casa.example.lan" || Domain("no valido!", "") != "" {
		t.Error("Domain")
	}
}
