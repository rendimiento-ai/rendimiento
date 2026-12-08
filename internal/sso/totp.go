package sso

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// A second factor for whoever signs in with a directory (LDAP): after the
// password, the six-digit code of an authenticator app (TOTP, RFC 6238:
// HMAC-SHA1, 30-second steps), and ten recovery codes, each good once, for
// a lost phone. An OpenID Connect provider asks for its own second factor;
// rendimiento only checks that it did (OIDCConfig.RequireMFA).

// TOTPStep is how long one code lasts.
const TOTPStep = 30 * time.Second

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewTOTPKey is a new random key (160 bits, as RFC 4226 suggests), in
// base32 as the apps take it.
func NewTOTPKey() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return b32.EncodeToString(b)
}

// TOTPURI is the otpauth:// address an app reads from the QR code.
func TOTPURI(issuer, account, key string) string {
	q := url.Values{}
	q.Set("secret", key)
	q.Set("issuer", issuer)
	return "otpauth://totp/" + url.PathEscape(issuer+":"+account) + "?" + q.Encode()
}

// totpCode is the code of the key at a step.
func totpCode(key []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	n := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1000000)
}

// TOTPCode is the key's code at t (for tests, and to show what an app
// would say).
func TOTPCode(key string, t time.Time) string {
	raw, err := b32.DecodeString(strings.ToUpper(strings.ReplaceAll(key, " ", "")))
	if err != nil {
		return ""
	}
	return totpCode(raw, t.Unix()/int64(TOTPStep/time.Second))
}

// CheckTOTP says whether code is the key's at now, or one step before or
// after (a phone's clock a little off), and later than after, the step of
// the last code it took: a code seen once does not work again. It answers
// the step the code was for.
func CheckTOTP(key, code string, now time.Time, after int64) (int64, bool) {
	raw, err := b32.DecodeString(strings.ToUpper(strings.ReplaceAll(key, " ", "")))
	if err != nil || len(raw) == 0 {
		return 0, false
	}
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != 6 {
		return 0, false
	}
	at := now.Unix() / int64(TOTPStep/time.Second)
	for _, step := range []int64{at - 1, at, at + 1} {
		if step > after && subtle.ConstantTimeCompare([]byte(totpCode(raw, step)), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// recoveryAlphabet leaves out what reads alike (0 and O, 1 and I).
const recoveryAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// NewRecoveryCodes are ten codes like 7KQ2-M9XD, and what is kept of them:
// RecoveryHash of each.
func NewRecoveryCodes() (codes, hashes []string) {
	for range 10 {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		var sb strings.Builder
		for i, c := range b {
			if i == 4 {
				sb.WriteByte('-')
			}
			sb.WriteByte(recoveryAlphabet[int(c)%len(recoveryAlphabet)])
		}
		codes = append(codes, sb.String())
		hashes = append(hashes, RecoveryHash(sb.String()))
	}
	return codes, hashes
}

// RecoveryHash is what is kept of a recovery code: its SHA-256, without
// the dash, spaces or case (7kq2 m9xd is 7KQ2-M9XD).
func RecoveryHash(code string) string {
	var sb strings.Builder
	for _, r := range strings.ToUpper(code) {
		if r != '-' && r != ' ' {
			sb.WriteRune(r)
		}
	}
	sum := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(sum[:])
}

// IsRecoveryCode says whether what was typed looks like a recovery code
// rather than an app's six digits.
func IsRecoveryCode(code string) bool {
	n := 0
	for _, r := range strings.ToUpper(code) {
		switch {
		case r == '-' || r == ' ':
		case strings.ContainsRune(recoveryAlphabet, r) || r == '0' || r == '1' || r == 'O' || r == 'I':
			n++
		default:
			return false
		}
	}
	return n == 8
}

// Second-factor modes of a directory (LDAPConfig.SecondFactor).
const (
	FactorOff    = ""       // the password alone
	FactorAll    = "all"    // everyone, after the password
	FactorAdmins = "admins" // whoever is an administrator of the organization
)

// mfaMethods are the amr values (RFC 8176) that mean a second factor.
var mfaMethods = map[string]bool{"mfa": true, "otp": true, "hwk": true, "swk": true, "sms": true, "fpt": true, "face": true, "iris": true, "pop": true, "sc": true, "webauthn": true}

// UsedSecondFactor says whether the provider says the person used a second
// factor: an amr method that is one, or, when the connection names one, the
// acr level.
func (c OIDCConfig) UsedSecondFactor(p *Person) bool {
	for _, m := range p.AMR {
		if mfaMethods[strings.ToLower(m)] {
			return true
		}
	}
	acr := strings.TrimSpace(c.MFAAcr)
	return acr != "" && p.ACR == acr
}
