package imagen

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	soloAmd = `{"manifests":[{"digest":"sha256:amd","platform":{"architecture":"amd64","os":"linux"}},{"digest":"sha256:att","platform":{"architecture":"unknown","os":"unknown"}}]}`
	ambas   = `{"manifests":[{"digest":"sha256:amd","platform":{"architecture":"amd64","os":"linux"}},{"digest":"sha256:arm","platform":{"architecture":"arm64","os":"linux","variant":"v8"}}]}`
	arm32   = `{"manifests":[{"digest":"sha256:arm","platform":{"architecture":"arm","os":"linux","variant":"v7"}}]}`
)

func TestTiene(t *testing.T) {
	var pedidos atomic.Int32
	nueva := atomic.Value{}
	nueva.Store(soloAmd)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pedidos.Add(1)
		indice := map[string]string{
			"/v2/library/maven/manifests/3.10.2":   nueva.Load().(string),
			"/v2/library/maven/manifests/sha256:d": soloAmd,
			"/v2/shop/base/manifests/both":         ambas,
			"/v2/shop/base/manifests/arm32":        arm32,
			"/v2/shop/base/manifests/sin":          `{"manifests":[{"digest":"sha256:x"}]}`,
			"/v2/shop/base/manifests/windows":      `{"manifests":[{"digest":"sha256:x","platform":{"architecture":"amd64","os":"windows"}}]}`,
		}
		if b, ok := indice[r.URL.Path]; ok {
			w.Header().Set("Content-Type", mtOCIIndex)
			_, _ = w.Write([]byte(b))
			return
		}
		switch r.URL.Path {
		case "/v2/shop/base/manifests/single":
			w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
			_, _ = w.Write([]byte(`{"config":{"digest":"sha256:cfg"}}`))
		case "/v2/shop/base/manifests/limit":
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(h) // a mirror in the cluster, without TLS
	t.Cleanup(srv.Close)
	espejo := strings.TrimPrefix(srv.URL, "http://")
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	l := &Lector{HTTP: srv.Client(), Espejos: map[string]string{"docker.io": espejo, "ghcr.io": srv.URL + "/"}, ahora: func() time.Time { return now }}
	ctx := context.Background()

	for _, c := range []struct {
		image, arch string
		tiene, sabe bool
	}{
		{"maven:3.10.2", "arm64", false, true},
		{"maven:3.10.2", "amd64", true, true},
		{"docker.io/library/maven:3.10.2@sha256:d", "arm64", false, true},
		{"ghcr.io/shop/base:both", "arm64", true, true},
		{"ghcr.io/shop/base:arm32", "arm64", true, true}, // BuildKit takes the 32-bit one
		{"ghcr.io/shop/base:arm32", "amd64", false, true},
		{"ghcr.io/shop/base:single", "arm64", true, true}, // no list: BuildKit uses it as it is
		{"ghcr.io/shop/base:sin", "arm64", true, true},    // one that does not say
		{"ghcr.io/shop/base:windows", "arm64", false, false},
		{"ghcr.io/shop/base:limit", "arm64", false, false}, // cannot tell
		{"ghcr.io/shop/base:gone", "arm64", false, false},
	} {
		tiene, err := l.Tiene(ctx, c.image, c.arch)
		if tiene != c.tiene || (err == nil) != c.sabe {
			t.Errorf("%s for %s: %v, %v", c.image, c.arch, tiene, err)
		}
	}

	// A no is asked again after ten minutes; a yes, a day later.
	n := pedidos.Load()
	nueva.Store(ambas)
	if tiene, _ := l.Tiene(ctx, "maven:3.10.2", "arm64"); tiene || pedidos.Load() != n {
		t.Fatalf("asked again at once: %v, %d → %d", tiene, n, pedidos.Load())
	}
	now = now.Add(11 * time.Minute)
	if tiene, err := l.Tiene(ctx, "maven:3.10.2", "arm64"); !tiene {
		t.Fatalf("its arm64 came, and it is not seen: %v", err)
	}
	n = pedidos.Load()
	now = now.Add(20 * time.Hour)
	if tiene, _ := l.Tiene(ctx, "maven:3.10.2", "arm64"); !tiene || pedidos.Load() != n {
		t.Fatal("a yes is asked again within the day")
	}

	// «Nothing external» refuses an address before it is asked.
	l.Permite = func(_ context.Context, a string) error { return errors.New("outside: " + a) }
	if _, err := l.Tiene(ctx, "quay.io/shop/base:both", "arm64"); err == nil || !strings.Contains(err.Error(), "outside: https://quay.io/v2/") {
		t.Fatalf("asked outside: %v", err)
	}
}

func TestBases(t *testing.T) {
	for nombre, c := range map[string]struct {
		archivo string
		args    map[string]string
		quiere  []Base
	}{
		"one stage": {"FROM node:26-slim\nRUN npm ci\n", nil, []Base{{"node:26-slim", "arm64", 1}}},
		"stages, comments and lower case": {"# syntax=docker/dockerfile:1\n# FROM old:1\nfrom maven:3.10 as Build\nRUN mvn package\n\nFROM eclipse-temurin:25-jre\nCOPY --from=build /app /app\n", nil,
			[]Base{{"maven:3.10", "arm64", 3}, {"eclipse-temurin:25-jre", "arm64", 6}}},
		"a stage nobody uses is not built": {"FROM amd-only:1 AS sobra\nFROM alpine:3\nRUN true\n", nil, []Base{{"alpine:3", "arm64", 2}}},
		"through other stages, by number and mount": {"FROM a:1 AS uno\nFROM b:1\nFROM c:1 AS tres\nFROM uno\nCOPY --chown=1:1 --from=1 /x /x\nRUN --mount=type=bind,from=tres,target=/t --network=none true\n", nil,
			[]Base{{"a:1", "arm64", 1}, {"b:1", "arm64", 2}, {"c:1", "arm64", 3}}},
		"an image copied out of": {"FROM scratch\nCOPY --from=busybox:1 /bin/sh /sh\n", nil, []Base{{"busybox:1", "arm64", 2}}},
		"arguments": {"ARG V=20 R=docker.io\nARG IMG=${R}/node:${V}\nFROM $IMG AS a\nFROM python:${PY:-3.15}-slim\nCOPY --from=a / /\n", map[string]string{"V": "26"},
			[]Base{{"docker.io/node:26", "arm64", 3}, {"python:3.15-slim", "arm64", 4}}},
		"an argument with no value is not guessed":   {"ARG BASE\nFROM ${BASE}\n", nil, nil},
		"a given argument the file does not declare": {"FROM x:$V\n", map[string]string{"V": "1"}, nil},
		"platforms": {"FROM --platform=$BUILDPLATFORM golang:1 AS b\nFROM --platform=linux/amd64 tool:1 AS t\nFROM --platform=windows/amd64 w:1 AS w\nFROM --platform=$OTRA z:1 AS z\nFROM alpine:3\nCOPY --from=b / /\nCOPY --from=t / /\nCOPY --from=w / /\nCOPY --from=z / /\n", nil,
			[]Base{{"golang:1", "arm64", 1}, {"tool:1", "amd64", 2}, {"alpine:3", "arm64", 5}}},
		"continued lines and heredocs": {"FROM \\\n  # why\n  alpine:3 \\\n  AS a\nRUN <<EOF\nFROM no:1\nEOF\nRUN echo $((1<<X))\nFROM a\nCOPY <<-'B' /x\nFROM no:2\nB\nRUN echo \\\n  FROM no:3\n", nil,
			[]Base{{"alpine:3", "arm64", 1}}},
		"another escape":       {"# escape=`\r\nFROM alpine:3\r\nRUN dir C:\\\r\nFROM debian:13\r\n", nil, []Base{{"debian:13", "arm64", 4}}},
		"the same image twice": {"FROM node:26 AS a\nFROM node:26\nCOPY --from=a / /\n", nil, []Base{{"node:26", "arm64", 1}}},
		"no FROM":              {"RUN true\n", nil, nil},
		"empty":                {"", nil, nil},
	} {
		if got := Bases(c.archivo, c.args, "arm64"); !reflect.DeepEqual(got, c.quiere) {
			t.Errorf("%s: %+v, want %+v", nombre, got, c.quiere)
		}
	}
}
