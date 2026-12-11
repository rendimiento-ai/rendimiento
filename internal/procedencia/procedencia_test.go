package procedencia

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// registroFalso is just enough of the distribution API: manifests by tag
// or digest, blobs, and uploads.
type registroFalso struct {
	mu        sync.Mutex
	manifests map[string][]byte // repo/ref
	tipos     map[string]string
	blobs     map[string][]byte // repo/digest
}

func nuevoFalso() *registroFalso {
	return &registroFalso{manifests: map[string][]byte{}, tipos: map[string]string{}, blobs: map[string][]byte{}}
}

func (f *registroFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := strings.TrimPrefix(r.URL.Path, "/v2/")
	switch {
	case strings.Contains(p, "/manifests/"):
		i := strings.Index(p, "/manifests/")
		repo, ref := p[:i], p[i+len("/manifests/"):]
		if r.Method == http.MethodPut {
			body, _ := io.ReadAll(r.Body)
			d := digestDe(body)
			f.manifests[repo+"/"+ref], f.manifests[repo+"/"+d] = body, body
			f.tipos[repo+"/"+ref], f.tipos[repo+"/"+d] = r.Header.Get("Content-Type"), r.Header.Get("Content-Type")
			w.Header().Set("Docker-Content-Digest", d)
			w.WriteHeader(http.StatusCreated)
			return
		}
		body, ok := f.manifests[repo+"/"+ref]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", f.tipos[repo+"/"+ref])
		w.Header().Set("Docker-Content-Digest", digestDe(body))
		if r.Method == http.MethodGet {
			_, _ = w.Write(body)
		}
	case strings.HasSuffix(p, "/blobs/uploads/"):
		w.Header().Set("Location", "/v2/"+strings.TrimSuffix(p, "blobs/uploads/")+"blobs/uploads/u1?state=x")
		w.WriteHeader(http.StatusAccepted)
	case strings.Contains(p, "/blobs/uploads/"):
		repo := p[:strings.Index(p, "/blobs/")]
		body, _ := io.ReadAll(r.Body)
		if d := r.URL.Query().Get("digest"); d != digestDe(body) || r.URL.Query().Get("state") != "x" {
			http.Error(w, "bad digest", http.StatusBadRequest)
			return
		}
		f.blobs[repo+"/"+digestDe(body)] = body
		w.WriteHeader(http.StatusCreated)
	case strings.Contains(p, "/blobs/"):
		i := strings.Index(p, "/blobs/")
		body, ok := f.blobs[p[:i]+"/"+p[i+len("/blobs/"):]]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodGet {
			_, _ = w.Write(body)
		}
	default:
		http.NotFound(w, r)
	}
}

// conImagen puts an image manifest at repo:tag and returns its digest.
func (f *registroFalso) conImagen(repo, tag string) string {
	body := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","layers":[]}` + tag)
	d := digestDe(body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.manifests[repo+"/"+tag], f.manifests[repo+"/"+d] = body, body
	f.tipos[repo+"/"+tag], f.tipos[repo+"/"+d] = mtManifest, mtManifest
	return d
}

func probar(t *testing.T) (*registroFalso, string, Registro) {
	t.Helper()
	f := nuevoFalso()
	srv := httptest.NewTLSServer(f)
	t.Cleanup(srv.Close)
	return f, strings.TrimPrefix(srv.URL, "https://"), Registro{HTTP: srv.Client()}
}

func TestFirmarYRevisar(t *testing.T) {
	f, host, reg := probar(t)
	digest := f.conImagen("app/web", "abc123")
	k, err := NuevaLlave()
	if err != nil {
		t.Fatal(err)
	}
	firmante := &Firmante{Llave: k, Registro: reg}
	ref := host + "/app/web@" + digest
	c := Constancia{App: "web", Commit: "abc123", Branch: "feature/encargo-7-algo", Run: 41,
		Encargos: []Encargo{{ID: 7, Title: "Algo", Agent: "claude"}}}
	got, err := firmante.Firmar(context.Background(), ref, c)
	if err != nil || got != ref {
		t.Fatalf("sign: %q %v", got, err)
	}
	// The release's signature joins the build's, through the tag.
	if _, err := firmante.Firmar(context.Background(), host+"/app/web:abc123", Constancia{App: "web", Commit: "abc123", Run: 42, Release: 3, Policies: []string{"docs"}}); err != nil {
		t.Fatal(err)
	}
	rev := Revisor{Publica: &k.PublicKey, Registro: reg}
	d, cs, err := rev.Constancias(context.Background(), host+"/app/web:abc123")
	if err != nil || d != digest || len(cs) != 2 {
		t.Fatalf("check: %s %d %v", d, len(cs), err)
	}
	if cs[0].Run != 41 || cs[0].Encargos[0].ID != 7 || cs[0].Reference != ref || cs[1].Release != 3 || cs[1].Policies[0] != "docs" || cs[1].Signed == "" {
		t.Errorf("provenance: %+v", cs)
	}
	// What cosign reads: one simple-signing layer per signature, with its
	// annotation, and the config listing them.
	var m manifiesto
	_ = json.Unmarshal(f.manifests["app/web/"+etiquetaFirma(digest)], &m)
	if len(m.Layers) != 2 || m.Layers[0].MediaType != mtFirma || m.Layers[1].Annotations[anotacionFirma] == "" || m.Config.MediaType != mtConfig {
		t.Errorf("signature manifest: %+v", m)
	}

	otra, _ := NuevaLlave()
	if _, _, err := (Revisor{Publica: &otra.PublicKey, Registro: reg}).Constancias(context.Background(), ref); !errors.Is(err, ErrNoFirmada) {
		t.Errorf("another key: %v", err)
	}
	sin := f.conImagen("app/web", "def456")
	if _, _, err := rev.Constancias(context.Background(), host+"/app/web@"+sin); !errors.Is(err, ErrNoFirmada) {
		t.Errorf("an image never signed: %v", err)
	}
}

func TestRevisarPayload(t *testing.T) {
	k, _ := NuevaLlave()
	p, _ := Payload("registry.example.lan:5000/app/web", "sha256:aa", Constancia{App: "web", Run: 1})
	sig, _ := Firmar(k, p)
	if _, err := Revisar(&k.PublicKey, p, sig, "registry.example.lan:5000/app/web", "sha256:aa"); err != nil {
		t.Fatal(err)
	}
	if _, err := Revisar(&k.PublicKey, p, sig, "registry.example.lan:5000/app/web", "sha256:bb"); err == nil {
		t.Error("a signature of another digest passed")
	}
	if _, err := Revisar(&k.PublicKey, p, sig, "registry.example.lan:5000/otra", "sha256:aa"); err == nil {
		t.Error("a signature of another repository passed")
	}
	cambiada := []byte(strings.Replace(string(p), `"run":1`, `"run":2`, 1))
	if _, err := Revisar(&k.PublicKey, cambiada, sig, "registry.example.lan:5000/app/web", "sha256:aa"); !errors.Is(err, ErrNoFirmada) {
		t.Errorf("a payload changed after signing: %v", err)
	}
	priv, pub, err := PEMs(k)
	if err != nil || !strings.Contains(string(pub), "PUBLIC KEY") {
		t.Fatalf("PEM: %v", err)
	}
	k2, err := LeerLlave(priv)
	if err != nil || !k2.PublicKey.Equal(&k.PublicKey) {
		t.Fatalf("read back: %v", err)
	}
}

func TestPartir(t *testing.T) {
	for ref, want := range map[string][4]string{
		"registry.example.lan:5000/app/web@sha256:aa": {"registry.example.lan:5000", "app/web", "", "sha256:aa"},
		"registry.example.lan:5000/web:1.2":           {"registry.example.lan:5000", "web", "1.2", ""},
		"postgres:16-alpine":                          {"docker.io", "library/postgres", "16-alpine", ""},
		"ghcr.io/owner/img":                           {"ghcr.io", "owner/img", "latest", ""},
		"owner/img:2":                                 {"docker.io", "owner/img", "2", ""},
		"localhost/img":                               {"localhost", "img", "latest", ""},
	} {
		h, r, tg, d := partir(ref)
		if [4]string{h, r, tg, d} != want {
			t.Errorf("%s: %q %q %q %q", ref, h, r, tg, d)
		}
	}
}

func pedido(t *testing.T, ns string, imgs ...string) *admissionv1.AdmissionRequest {
	t.Helper()
	pod := corev1.Pod{ObjectMeta: metav1.ObjectMeta{GenerateName: "web-"}}
	for _, i := range imgs {
		pod.Spec.Containers = append(pod.Spec.Containers, corev1.Container{Name: "c", Image: i})
	}
	raw, _ := json.Marshal(pod)
	return &admissionv1.AdmissionRequest{UID: "u1", Namespace: ns, Kind: metav1.GroupVersionKind{Version: "v1", Kind: "Pod"}, Object: runtime.RawExtension{Raw: raw}}
}

func TestAdmision(t *testing.T) {
	f, host, reg := probar(t)
	k, _ := NuevaLlave()
	firmada := host + "/app/web@" + f.conImagen("app/web", "1")
	if _, err := (&Firmante{Llave: k, Registro: reg}).Firmar(context.Background(), firmada, Constancia{App: "web"}); err != nil {
		t.Fatal(err)
	}
	ajena := host + "/app/web@" + f.conImagen("app/web", "2")
	var avisos []Aviso
	a := &Admision{
		Modo: ModoAvisar, Revisor: Revisor{Publica: &k.PublicKey, Registro: reg}, RegistroHost: host,
		Liberadas: func(_ context.Context, ns string) (map[string]bool, error) {
			return map[string]bool{"postgres:16-alpine": ns == "web"}, nil
		},
		Confiables: []string{"ghcr.io/open-telemetry/"},
		Anotar:     func(_ context.Context, av Aviso) { avisos = append(avisos, av) },
	}
	ok := a.Revisar(context.Background(), pedido(t, "web", firmada, "postgres:16-alpine", "ghcr.io/open-telemetry/autoinstrumentation-java:2"))
	if !ok.Allowed || len(ok.Warnings) > 0 || len(avisos) > 0 {
		t.Fatalf("signed, released and trusted images: %+v %+v", ok, avisos)
	}
	av := a.Revisar(context.Background(), pedido(t, "web", ajena, "nginx:latest"))
	if !av.Allowed || len(av.Warnings) != 1 || len(avisos) != 2 || avisos[0].Rechazada || avisos[0].Objeto != "pod/web-…" {
		t.Fatalf("warn mode: %+v %+v", av, avisos)
	}
	if !strings.Contains(av.Warnings[0], "has no signature of this platform") || !strings.Contains(av.Warnings[0], "nginx:latest is not an image of the platform's registry") {
		t.Errorf("warning: %s", av.Warnings[0])
	}
	a.Modo = ModoRechazar
	if no := a.Revisar(context.Background(), pedido(t, "otra", "postgres:16-alpine")); no.Allowed || no.Result == nil || no.Result.Code != http.StatusForbidden {
		t.Errorf("a released image of another app's namespace: %+v", no)
	}
	if si := a.Revisar(context.Background(), pedido(t, "otra", firmada)); !si.Allowed {
		t.Errorf("a signed image is fine in any app's namespace: %+v", si)
	}
	if ModoDe("Rechazar") != ModoRechazar || ModoDe("warn") != ModoAvisar || ModoDe("") != ModoApagado {
		t.Error("ModoDe")
	}
}
