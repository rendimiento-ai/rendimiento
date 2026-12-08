package sso

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"
)

func TestTOTP(t *testing.T) {
	// RFC 6238's SHA-1 vectors, the last six digits.
	key := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	for at, code := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037"} {
		step, ok := CheckTOTP(key, code, time.Unix(at, 0), 0)
		if !ok || step != at/30 {
			t.Errorf("%d: %s not taken (step %d)", at, code, step)
		}
		if _, ok := CheckTOTP(key, code, time.Unix(at, 0), at/30); ok {
			t.Errorf("%d: the same code taken twice", at)
		}
	}
	now := time.Unix(1111111109, 0)
	if _, ok := CheckTOTP(key, "081804", now.Add(30*time.Second), 0); !ok {
		t.Error("a code one step old was refused")
	}
	if _, ok := CheckTOTP(key, "081804", now.Add(90*time.Second), 0); ok {
		t.Error("a code three steps old was taken")
	}
	for _, bad := range []string{"", "08180", "0818045", "abcdef"} {
		if _, ok := CheckTOTP(key, bad, now, 0); ok {
			t.Errorf("%q taken", bad)
		}
	}
	if _, ok := CheckTOTP("no es base32!", "081804", now, 0); ok {
		t.Error("a bad key took a code")
	}
	if k := NewTOTPKey(); len(k) != 32 || k == NewTOTPKey() {
		t.Errorf("key %q", k)
	}
	uri := TOTPURI("rendimiento", "beto@ldap.example.lan", "ABC")
	if !strings.HasPrefix(uri, "otpauth://totp/rendimiento:beto@ldap.example.lan?") || !strings.Contains(uri, "secret=ABC") || !strings.Contains(uri, "issuer=rendimiento") {
		t.Errorf("uri %s", uri)
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, hashes := NewRecoveryCodes()
	if len(codes) != 10 || len(hashes) != 10 {
		t.Fatalf("%d codes", len(codes))
	}
	seen := map[string]bool{}
	for i, c := range codes {
		if len(c) != 9 || c[4] != '-' || seen[c] || !IsRecoveryCode(c) {
			t.Errorf("code %q", c)
		}
		seen[c] = true
		if RecoveryHash(strings.ToLower(strings.ReplaceAll(c, "-", " "))) != hashes[i] {
			t.Errorf("%q does not match typed another way", c)
		}
	}
	for _, s := range []string{"123456", "7KQ2-M9X", "7KQ2-M9XD-1"} {
		if IsRecoveryCode(s) {
			t.Errorf("%q looks like a recovery code", s)
		}
	}
}

func TestUsedSecondFactor(t *testing.T) {
	c := OIDCConfig{RequireMFA: true}
	for amr, want := range map[string]bool{"pwd": false, "pwd otp": true, "MFA": true, "hwk": true, "": false} {
		p := &Person{AMR: strings.Fields(amr)}
		if c.UsedSecondFactor(p) != want {
			t.Errorf("amr %q: %v", amr, !want)
		}
	}
	c.MFAAcr = "gold"
	if !c.UsedSecondFactor(&Person{ACR: "gold"}) || c.UsedSecondFactor(&Person{ACR: "1"}) {
		t.Error("acr")
	}
	p, err := personOf(OIDCConfig{}, map[string]any{"sub": "1", "preferred_username": "ana", "amr": []any{"pwd", "otp"}, "acr": "gold"})
	if err != nil || strings.Join(p.AMR, " ") != "pwd otp" || p.ACR != "gold" {
		t.Fatalf("%+v %v", p, err)
	}
}
