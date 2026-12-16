package openbao_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/openbao"
	"github.com/rendimiento-ai/rendimiento/internal/openbao/openbaotest"
)

// fuente is a Fuente signed in to bao with Kubernetes auth, with the
// service account's token in a file of the test's.
func fuente(t *testing.T, bao *openbaotest.Server) *openbao.Fuente {
	t.Helper()
	jwt := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(jwt, []byte(bao.JWT+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := openbao.ConfigFromEnv(func(k string) string {
		return map[string]string{"OPENBAO_ADDR": bao.URL + "/", "OPENBAO_JWT_FILE": jwt}[k]
	})
	f, err := openbao.Nueva(cfg)
	if err != nil || f == nil {
		t.Fatalf("Nueva: %v, %v", f, err)
	}
	return f
}

func TestOffWithoutAddress(t *testing.T) {
	cfg := openbao.ConfigFromEnv(func(string) string { return "" })
	if cfg.On() {
		t.Fatal("OpenBao is on without OPENBAO_ADDR")
	}
	f, err := openbao.Nueva(cfg)
	if f != nil || err != nil {
		t.Fatalf("Nueva with OpenBao off = %v, %v; want nil, nil", f, err)
	}
	// A nil Fuente reads nothing, so callers need no check.
	got, digest, err := f.Traer(context.Background(), "shop", []string{"pagos"})
	if got != nil || digest != "" || err != nil {
		t.Fatalf("nil Fuente's Traer = %v, %q, %v", got, digest, err)
	}
}

func TestConfigDefaultsAndValidate(t *testing.T) {
	cfg := openbao.ConfigFromEnv(func(k string) string {
		return map[string]string{"OPENBAO_ADDR": " https://openbao.example.lan:8200/ "}[k]
	})
	if cfg.Addr != "https://openbao.example.lan:8200" || cfg.Mount != "secret" || cfg.Prefix != "rendimiento" ||
		cfg.Auth != openbao.AuthKubernetes || cfg.Role != "rendimiento" || cfg.AuthPath != "kubernetes" {
		t.Fatalf("defaults: %+v", cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]openbao.Config{
		"address":     {Addr: "openbao:8200", Mount: "secret", Prefix: "p", Auth: openbao.AuthKubernetes, Role: "r"},
		"auth":        {Addr: "https://openbao.example.lan", Mount: "secret", Prefix: "p", Auth: "userpass"},
		"token file":  {Addr: "https://openbao.example.lan", Mount: "secret", Prefix: "p", Auth: openbao.AuthToken},
		"empty mount": {Addr: "https://openbao.example.lan", Prefix: "p", Auth: openbao.AuthKubernetes, Role: "r"},
	} {
		if bad.Validate() == nil {
			t.Errorf("%s: Validate passed %+v", name, bad)
		}
	}
}

func TestLeer(t *testing.T) {
	bao := openbaotest.New(t)
	bao.Put("rendimiento/shop/pagos", map[string]string{"STRIPE_SECRET_KEY": "valor-de-prueba"})
	f := fuente(t, bao)
	ctx := context.Background()

	sec, ok, err := f.Leer(ctx, "shop", "pagos")
	if err != nil || !ok {
		t.Fatalf("Leer = %v, %v", ok, err)
	}
	if string(sec.Data["STRIPE_SECRET_KEY"]) != "valor-de-prueba" || sec.Version != 1 {
		t.Fatalf("secret = %+v", sec)
	}
	if got := f.Ruta("shop", "pagos"); got != "secret/rendimiento/shop/pagos" {
		t.Fatalf("Ruta = %q", got)
	}

	// Another app's secret, or one OpenBao does not have: not there.
	if _, ok, err := f.Leer(ctx, "otra", "pagos"); ok || err != nil {
		t.Fatalf("another app's secret: %v, %v", ok, err)
	}
	// A deleted version: not there either.
	bao.Delete("rendimiento/shop/pagos")
	if _, ok, err := f.Leer(ctx, "shop", "pagos"); ok || err != nil {
		t.Fatalf("deleted secret: %v, %v", ok, err)
	}
	if bao.Logins != 1 {
		t.Fatalf("signed in %d times, want once (the token is kept)", bao.Logins)
	}
}

func TestLeerSignsInAgainWhenRefused(t *testing.T) {
	bao := openbaotest.New(t)
	bao.Put("rendimiento/shop/pagos", map[string]string{"K": "v"})
	f := fuente(t, bao)
	ctx := context.Background()
	if _, _, err := f.Leer(ctx, "shop", "pagos"); err != nil {
		t.Fatal(err)
	}
	bao.Expire()
	if _, ok, err := f.Leer(ctx, "shop", "pagos"); !ok || err != nil {
		t.Fatalf("after the token ran out: %v, %v", ok, err)
	}
	if bao.Logins != 2 {
		t.Fatalf("signed in %d times, want 2", bao.Logins)
	}
}

func TestLeerRefusedSaysSoWithoutValues(t *testing.T) {
	bao := openbaotest.New(t)
	bao.Put("rendimiento/shop/pagos", map[string]string{"K": "valor-que-no-sale"})
	bao.Role = "otro-rol" // the platform's role is not the one OpenBao knows
	f := fuente(t, bao)
	_, _, err := f.Leer(context.Background(), "shop", "pagos")
	if !errors.Is(err, openbao.ErrNoPermitido) {
		t.Fatalf("err = %v, want ErrNoPermitido", err)
	}
	if strings.Contains(err.Error(), "valor-que-no-sale") || strings.Contains(err.Error(), bao.JWT) {
		t.Fatalf("the error shows a value: %v", err)
	}
}

func TestTokenAuth(t *testing.T) {
	bao := openbaotest.New(t)
	bao.Put("rendimiento/shop/pagos", map[string]string{"K": "v"})
	tok := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tok, []byte(bao.Token), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := openbao.Nueva(openbao.Config{Addr: bao.URL, Mount: "secret", Prefix: "rendimiento", Auth: openbao.AuthToken, TokenFile: tok})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := f.Leer(context.Background(), "shop", "pagos"); !ok || err != nil {
		t.Fatalf("Leer with a token file: %v, %v", ok, err)
	}
	if bao.Logins != 0 {
		t.Fatalf("signed in with Kubernetes auth %d times, want none", bao.Logins)
	}
}

func TestRevisar(t *testing.T) {
	bao := openbaotest.New(t)
	f := fuente(t, bao)
	ctx := context.Background()
	if v, err := f.Revisar(ctx); err != nil || v != "2.3.1" {
		t.Fatalf("Revisar = %q, %v", v, err)
	}
	bao.Sealed = true
	if _, err := f.Revisar(ctx); err == nil || !strings.Contains(err.Error(), "sealed") {
		t.Fatalf("sealed OpenBao: %v", err)
	}
	bao.Close()
	if _, err := f.Revisar(ctx); err == nil {
		t.Fatal("Revisar passed with OpenBao down")
	}
}

func TestTraerDigestFollowsVersions(t *testing.T) {
	bao := openbaotest.New(t)
	bao.Put("rendimiento/shop/pagos", map[string]string{"K": "uno"})
	f := fuente(t, bao)
	ctx := context.Background()

	got, d1, err := f.Traer(ctx, "shop", []string{"pagos", "correo", "pagos"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "correo" || got[0].Secreto != nil || got[1].Name != "pagos" || got[1].Secreto == nil {
		t.Fatalf("Traer = %+v", got)
	}
	if got[1].Ruta != "secret/rendimiento/shop/pagos" {
		t.Fatalf("Ruta = %q", got[1].Ruta)
	}
	_, same, _ := f.Traer(ctx, "shop", []string{"correo", "pagos"})
	if same != d1 {
		t.Fatalf("digest changed with nothing new: %q, %q", d1, same)
	}
	bao.Put("rendimiento/shop/pagos", map[string]string{"K": "dos"})
	_, d2, _ := f.Traer(ctx, "shop", []string{"correo", "pagos"})
	if d2 == d1 {
		t.Fatal("digest did not change with a new version")
	}
	if strings.Contains(d2, "dos") || strings.Contains(d1, "uno") {
		t.Fatal("the digest holds a value")
	}
}
