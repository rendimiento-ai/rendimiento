package sso

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// LDAPConfig is what an administrator writes to connect a directory
// (OpenLDAP, 389 Directory Server, FreeIPA, Active Directory, Samba, or an
// Authentik or Kanidm LDAP outpost). The service account's password is not
// here: it is kept with the platform's secrets (Keys).
type LDAPConfig struct {
	// URL is ldaps://ldap.example.lan (or ldap:// with StartTLS, or ldap://
	// alone only at home: the password then travels unencrypted).
	URL      string `json:"url"`
	StartTLS bool   `json:"startTls,omitempty"`
	// CACert is the PEM of the authority that signed the directory's
	// certificate, when it is not a public one (a CA of the house).
	CACert string `json:"caCert,omitempty"`
	// BindDN is the account the search is made as (cn=rendimiento,dc=...);
	// empty searches anonymously.
	BindDN string `json:"bindDn,omitempty"`
	// BaseDN is where people are searched (ou=people,dc=example,dc=lan).
	BaseDN string `json:"baseDn"`
	// UserFilter finds the person by what they typed, {user} standing for
	// it, escaped ((uid={user}) when empty; (sAMAccountName={user}) for
	// Active Directory).
	UserFilter string `json:"userFilter,omitempty"`
	// UsernameAttr, NameAttr and EmailAttr are read from the person's entry
	// (uid, cn and mail when empty).
	UsernameAttr string `json:"usernameAttr,omitempty"`
	NameAttr     string `json:"nameAttr,omitempty"`
	EmailAttr    string `json:"emailAttr,omitempty"`
	// GroupBaseDN, when set, is where groups are searched with GroupFilter
	// ({dn} the person's DN, {user} their username); empty reads the
	// person's memberOf.
	GroupBaseDN string `json:"groupBaseDn,omitempty"`
	GroupFilter string `json:"groupFilter,omitempty"`
	// GroupNameAttr names a group (cn when empty).
	GroupNameAttr string `json:"groupNameAttr,omitempty"`
	// SecondFactor asks, after the password, for an authenticator app's
	// code: FactorAll, FactorAdmins, or FactorOff (the password alone).
	SecondFactor string `json:"secondFactor,omitempty"`
}

const (
	defaultUserFilter  = "(uid={user})"
	defaultGroupFilter = "(|(member={dn})(uniqueMember={dn})(memberUid={user}))"
)

// NormalizeLDAPURL checks a directory's address: ldaps://, or ldap:// with
// StartTLS, or ldap:// alone only at home (the cluster, the home network).
func NormalizeLDAPURL(raw string, startTLS bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("the directory's address is missing, like ldaps://ldap.example.lan")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", fmt.Errorf("%q is not a directory address like ldaps://ldap.example.lan", raw)
	}
	switch u.Scheme {
	case "ldaps":
		if startTLS {
			return "", errors.New("ldaps:// is already encrypted: StartTLS is for ldap://")
		}
	case "ldap":
		if !startTLS && !local(u.Hostname()) {
			return "", fmt.Errorf("%s: a directory on the internet is reached with ldaps:// or StartTLS, so passwords travel encrypted", raw)
		}
	default:
		return "", fmt.Errorf("%q is not a directory address like ldaps://ldap.example.lan", raw)
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

// Encrypted says whether passwords travel encrypted to the directory.
func (c LDAPConfig) Encrypted() bool {
	return strings.HasPrefix(c.URL, "ldaps://") || c.StartTLS
}

// CheckLDAP refuses a configuration that cannot work: no base, a filter
// without {user} or with unbalanced parentheses, a CA that is not PEM.
func CheckLDAP(c LDAPConfig) error {
	if strings.TrimSpace(c.BaseDN) == "" {
		return errors.New("the base DN where people are searched is missing, like ou=people,dc=example,dc=lan")
	}
	for _, dn := range []string{c.BaseDN, c.BindDN, c.GroupBaseDN} {
		if dn == "" {
			continue
		}
		if _, err := parseDN(dn); err != nil {
			return fmt.Errorf("%q is not a DN like ou=people,dc=example,dc=lan", dn)
		}
	}
	f := c.UserFilter
	if f == "" {
		f = defaultUserFilter
	}
	if !strings.Contains(f, "{user}") {
		return errors.New("the user filter must have {user} where the username goes, like (uid={user})")
	}
	if _, err := compileFilter(strings.ReplaceAll(f, "{user}", "x")); err != nil {
		return fmt.Errorf("the user filter %s cannot be read: %v", f, err)
	}
	if c.GroupFilter != "" {
		g := strings.ReplaceAll(strings.ReplaceAll(c.GroupFilter, "{dn}", "x"), "{user}", "x")
		if _, err := compileFilter(g); err != nil {
			return fmt.Errorf("the group filter %s cannot be read: %v", c.GroupFilter, err)
		}
	}
	if c.CACert != "" {
		if !x509.NewCertPool().AppendCertsFromPEM([]byte(c.CACert)) {
			return errors.New("the directory's CA is not a PEM certificate")
		}
	}
	return nil
}

// Directory talks to the directories connected.
type Directory struct {
	// Dial opens a connection (DialLDAP when nil).
	Dial    func(ctx context.Context, address string, tlsConfig *tls.Config) (Conn, error)
	Timeout time.Duration
}

// ErrBadCredentials: no such person, or the wrong password. Which one is not
// said, to whoever tries.
var ErrBadCredentials = errors.New("wrong username or password")

func (d *Directory) timeout() time.Duration {
	if d.Timeout > 0 {
		return d.Timeout
	}
	return 10 * time.Second
}

func (d *Directory) seconds() int { return int(d.timeout() / time.Second) }

func (d *Directory) open(ctx context.Context, c LDAPConfig) (Conn, error) {
	u, err := url.Parse(c.URL)
	if err != nil {
		return nil, err
	}
	tc := &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}
	if c.CACert != "" {
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM([]byte(c.CACert))
		tc.RootCAs = pool
	}
	dial := d.Dial
	if dial == nil {
		dial = func(ctx context.Context, address string, tc *tls.Config) (Conn, error) {
			return DialLDAP(ctx, address, tc, d.timeout())
		}
	}
	conn, err := dial(ctx, c.URL, tc)
	if err != nil {
		return nil, fmt.Errorf("the directory cannot be reached: %w", err)
	}
	if c.StartTLS {
		if err := conn.StartTLS(tc); err != nil {
			conn.Close()
			return nil, fmt.Errorf("the directory did not start TLS: %w", err)
		}
	}
	return conn, nil
}

// bindService binds as the service account (or stays anonymous).
func bindService(conn Conn, c LDAPConfig, password string) error {
	if c.BindDN == "" {
		return nil
	}
	if err := conn.Bind(c.BindDN, password); err != nil {
		return fmt.Errorf("the directory refused the service account %s: %w", c.BindDN, err)
	}
	return nil
}

// Check connects, binds as the service account and searches the base:
// what an administrator's «Test» does.
func (d *Directory) Check(ctx context.Context, c LDAPConfig, bindPassword string) error {
	conn, err := d.open(ctx, c)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := bindService(conn, c, bindPassword); err != nil {
		return err
	}
	_, err = conn.Search(SearchRequest{BaseDN: c.BaseDN, Scope: ldapScopeBase, SizeLimit: 1, TimeLimit: d.seconds(), Filter: "(objectClass=*)", Attributes: []string{ldapNoAttributes}})
	if err != nil && ldapCode(err) != ldapSizeLimit {
		return fmt.Errorf("the base %s cannot be read: %w", c.BaseDN, err)
	}
	return nil
}

// SignIn proves a person with their username and password: it finds their
// entry as the service account, binds as them with the password (the
// directory checks it; the platform keeps it nowhere) and reads their
// groups. A missing person and a wrong password are both
// ErrBadCredentials.
func (d *Directory) SignIn(ctx context.Context, c LDAPConfig, bindPassword, username, password string) (*Person, error) {
	username = strings.TrimSpace(username)
	// An empty password is an anonymous bind, which many directories
	// accept: it would let anyone in.
	if username == "" || password == "" || len(username) > 256 || len(password) > 1024 {
		return nil, ErrBadCredentials
	}
	conn, err := d.open(ctx, c)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := bindService(conn, c, bindPassword); err != nil {
		return nil, err
	}
	attrs := attrOr(c.UsernameAttr, "uid")
	nameAttr, mailAttr := attrOr(c.NameAttr, "cn"), attrOr(c.EmailAttr, "mail")
	filter := c.UserFilter
	if filter == "" {
		filter = defaultUserFilter
	}
	filter = strings.ReplaceAll(filter, "{user}", EscapeFilter(username))
	found, err := conn.Search(SearchRequest{BaseDN: c.BaseDN, Scope: ldapScopeSubtree, SizeLimit: 2, TimeLimit: d.seconds(),
		Filter: filter, Attributes: []string{attrs, nameAttr, mailAttr, "memberOf"}})
	if err != nil && ldapCode(err) != ldapSizeLimit {
		return nil, fmt.Errorf("searching the directory: %w", err)
	}
	if err != nil || len(found) != 1 || found[0].DN == "" {
		// None, or more than one: which one would it be?
		return nil, ErrBadCredentials
	}
	e := found[0]
	if err := conn.Bind(e.DN, password); err != nil {
		if ldapCode(err) == ldapBadCredentials {
			return nil, ErrBadCredentials
		}
		return nil, fmt.Errorf("the directory did not check the password: %w", err)
	}
	p := &Person{ID: strings.ToLower(e.DN), Name: e.Value(nameAttr), Email: e.Value(mailAttr)}
	p.Username = Username(e.Value(attrs))
	if p.Username == "" {
		p.Username = Username(username)
	}
	if p.Username == "" {
		return nil, errors.New("the directory's entry has no usable username")
	}
	// Groups are read as the service account again: the person may not be
	// allowed to read them.
	if err := bindService(conn, c, bindPassword); err != nil {
		return nil, err
	}
	groupAttr := attrOr(c.GroupNameAttr, "cn")
	if c.GroupBaseDN == "" {
		for _, dn := range e.Values("memberOf") {
			if g := firstValue(dn, groupAttr); g != "" {
				p.Groups = append(p.Groups, g)
			}
		}
		return p, nil
	}
	gf := c.GroupFilter
	if gf == "" {
		gf = defaultGroupFilter
	}
	user := e.Value(attrs)
	if user == "" {
		user = username
	}
	gf = strings.ReplaceAll(strings.ReplaceAll(gf, "{dn}", EscapeFilter(e.DN)), "{user}", EscapeFilter(user))
	groups, err := conn.Search(SearchRequest{BaseDN: c.GroupBaseDN, Scope: ldapScopeSubtree, SizeLimit: 500, TimeLimit: d.seconds(),
		Filter: gf, Attributes: []string{groupAttr}})
	if err != nil && ldapCode(err) != ldapSizeLimit {
		return nil, fmt.Errorf("searching the person's groups: %w", err)
	}
	for _, g := range groups {
		if v := g.Value(groupAttr); v != "" {
			p.Groups = append(p.Groups, v)
		}
	}
	return p, nil
}

func attrOr(a, def string) string {
	if a = strings.TrimSpace(a); a != "" {
		return a
	}
	return def
}

// firstValue is a DN's first value of attr (cn=admins,ou=groups,... gives
// admins), or "".
func firstValue(dn, attr string) string {
	d, err := parseDN(dn)
	if err != nil || len(d) == 0 {
		return ""
	}
	for _, a := range d[0] {
		if strings.EqualFold(a.Type, attr) {
			return a.Value
		}
	}
	return ""
}
