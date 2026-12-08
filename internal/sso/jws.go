package sso

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"math/big"
	"strings"
)

// A JSON Web Signature in compact form (header.payload.signature) and the
// JSON Web Keys that check it: what an ID token is. Only the standard
// library: the platform adds no dependency for it, and only asymmetric
// algorithms are accepted (HS256 would make the client's secret a key).

// JWK is one of a provider's public keys.
type JWK struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	// RSA
	N string `json:"n"`
	E string `json:"e"`
	// EC (P-256, P-384, P-521) and OKP (Ed25519)
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

// JWKS is a provider's set of keys (its jwks_uri).
type JWKS struct {
	Keys []JWK `json:"keys"`
}

type jwsHeader struct {
	Alg  string `json:"alg"`
	Kid  string `json:"kid"`
	Typ  string `json:"typ"`
	Crit []any  `json:"crit"`
}

// parseJWS splits a compact JWS: its header, the bytes that were signed,
// the payload and the signature.
func parseJWS(raw string) (h jwsHeader, signed, payload, sig []byte, err error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return h, nil, nil, nil, errors.New("not a signed token (three parts)")
	}
	hb, err := b64(parts[0])
	if err != nil {
		return h, nil, nil, nil, fmt.Errorf("its header: %w", err)
	}
	if err := json.Unmarshal(hb, &h); err != nil {
		return h, nil, nil, nil, fmt.Errorf("its header: %w", err)
	}
	if len(h.Crit) > 0 {
		return h, nil, nil, nil, errors.New("it asks for extensions this platform does not know (crit)")
	}
	if payload, err = b64(parts[1]); err != nil {
		return h, nil, nil, nil, fmt.Errorf("its payload: %w", err)
	}
	if sig, err = b64(parts[2]); err != nil {
		return h, nil, nil, nil, fmt.Errorf("its signature: %w", err)
	}
	return h, []byte(parts[0] + "." + parts[1]), payload, sig, nil
}

func b64(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}

// Algorithms are the ones accepted.
var Algorithms = []string{"RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512", "EdDSA"}

func accepted(alg string) bool {
	for _, a := range Algorithms {
		if a == alg {
			return true
		}
	}
	return false
}

// verifyWith checks sig over signed with the key, for the header's
// algorithm. A key that says its algorithm must say the same one.
func verifyWith(k JWK, alg string, signed, sig []byte) error {
	if k.Use != "" && k.Use != "sig" {
		return errors.New("the key is not for signatures")
	}
	if k.Alg != "" && k.Alg != alg {
		return errors.New("the key is for another algorithm")
	}
	switch alg {
	case "RS256", "RS384", "RS512", "PS256", "PS384", "PS512":
		if k.Kty != "RSA" {
			return errors.New("not an RSA key")
		}
		pub, err := rsaKey(k)
		if err != nil {
			return err
		}
		h, digest := hashFor(alg[2:])
		if alg[0] == 'R' {
			return rsa.VerifyPKCS1v15(pub, h, digest(signed), sig)
		}
		return rsa.VerifyPSS(pub, h, digest(signed), sig, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: h})
	case "ES256", "ES384", "ES512":
		if k.Kty != "EC" {
			return errors.New("not an EC key")
		}
		curve, size := map[string]elliptic.Curve{"ES256": elliptic.P256(), "ES384": elliptic.P384(), "ES512": elliptic.P521()}[alg], map[string]int{"ES256": 32, "ES384": 48, "ES512": 66}[alg]
		pub, err := ecKey(k, curve)
		if err != nil {
			return err
		}
		if len(sig) != 2*size {
			return errors.New("the signature has the wrong size")
		}
		_, digest := hashFor(alg[2:])
		r, s := new(big.Int).SetBytes(sig[:size]), new(big.Int).SetBytes(sig[size:])
		if !ecdsa.Verify(pub, digest(signed), r, s) {
			return errors.New("the signature does not match")
		}
		return nil
	case "EdDSA":
		if k.Kty != "OKP" || k.Crv != "Ed25519" {
			return errors.New("not an Ed25519 key")
		}
		x, err := b64(k.X)
		if err != nil || len(x) != ed25519.PublicKeySize {
			return errors.New("the Ed25519 key cannot be read")
		}
		if !ed25519.Verify(ed25519.PublicKey(x), signed, sig) {
			return errors.New("the signature does not match")
		}
		return nil
	}
	return fmt.Errorf("the algorithm %s is not accepted", alg)
}

func hashFor(bits string) (crypto.Hash, func([]byte) []byte) {
	var h crypto.Hash
	var f func() hash.Hash
	switch bits {
	case "384":
		h, f = crypto.SHA384, sha512.New384
	case "512":
		h, f = crypto.SHA512, sha512.New
	default:
		h, f = crypto.SHA256, sha256.New
	}
	return h, func(b []byte) []byte {
		d := f()
		d.Write(b)
		return d.Sum(nil)
	}
}

func rsaKey(k JWK) (*rsa.PublicKey, error) {
	n, err := b64(k.N)
	if err != nil || len(n) == 0 {
		return nil, errors.New("the RSA key's modulus cannot be read")
	}
	e, err := b64(k.E)
	if err != nil || len(e) == 0 || len(e) > 4 {
		return nil, errors.New("the RSA key's exponent cannot be read")
	}
	pub := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	if pub.N.BitLen() < 2048 {
		return nil, errors.New("the RSA key is shorter than 2048 bits")
	}
	if pub.E < 3 || pub.E%2 == 0 {
		return nil, errors.New("the RSA key's exponent is not valid")
	}
	return pub, nil
}

func ecKey(k JWK, curve elliptic.Curve) (*ecdsa.PublicKey, error) {
	if k.Crv != curve.Params().Name {
		return nil, errors.New("the EC key is on another curve")
	}
	x, err1 := b64(k.X)
	y, err2 := b64(k.Y)
	if err1 != nil || err2 != nil {
		return nil, errors.New("the EC key cannot be read")
	}
	pub := &ecdsa.PublicKey{Curve: curve, X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
	if !curve.IsOnCurve(pub.X, pub.Y) {
		return nil, errors.New("the EC key is not on its curve")
	}
	return pub, nil
}
