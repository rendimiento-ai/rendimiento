package render

import (
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

func TestSeguridad(t *testing.T) {
	render := func(t *testing.T, yaml string, opt Options) *Objects {
		t.Helper()
		s, err := spec.Parse([]byte(yaml))
		if err != nil {
			t.Fatal(err)
		}
		objs, err := Render(Input{App: "tienda", Spec: *s, Images: map[string]string{"web": "w"}}, opt)
		if err != nil {
			t.Fatal(err)
		}
		return objs
	}
	const base = "services:\n  - name: web\n    port: 8080\n    domain: tienda.example.com\n"
	con := DefaultOptions()
	con.Encabezados = true

	t.Run("sin encabezados en el controlador: solo el límite", func(t *testing.T) {
		objs := render(t, base, DefaultOptions())
		ing := objs.Ingresses[0]
		if ing.Annotations[AnnotationLimitRPS] != "50" || ing.Annotations[AnnotationCustomHeaders] != "" || len(objs.ConfigMaps) != 0 {
			t.Fatalf("annotations %v, configmaps %d", ing.Annotations, len(objs.ConfigMaps))
		}
	})

	t.Run("una app nueva los lleva todos", func(t *testing.T) {
		objs := render(t, base, con)
		ing := objs.Ingresses[0]
		if ing.Annotations[AnnotationCustomHeaders] != "tienda/"+ConfigMapEncabezados || len(objs.ConfigMaps) != 1 {
			t.Fatalf("annotations %v, configmaps %d", ing.Annotations, len(objs.ConfigMaps))
		}
		cm := objs.ConfigMaps[0]
		for k, v := range spec.DefaultHeaders {
			if cm.Data[k] != v {
				t.Errorf("%s = %q, want %q", k, cm.Data[k], v)
			}
		}
		if cm.Namespace != "tienda" || cm.Labels[LabelApp] != "tienda" {
			t.Errorf("configmap %s/%s %v", cm.Namespace, cm.Name, cm.Labels)
		}
	})

	t.Run("una app que los cambia o los quita, con su porqué", func(t *testing.T) {
		objs := render(t, base+`security:
  headers:
    Content-Security-Policy: { remove: true, why: "manda la suya desde su código" }
    x-frame-options: { value: DENY, why: "nadie la muestra dentro de otra página" }
    Strict-Transport-Security: { remove: true, why: "un dominio de pruebas" }
  rateLimit: { rps: 200, why: "una API con muchos clientes detrás de una IP" }
`, con)
		cm, ing := objs.ConfigMaps[0], objs.Ingresses[0]
		if _, ok := cm.Data["Content-Security-Policy"]; ok {
			t.Errorf("CSP turned off is still there: %v", cm.Data)
		}
		if cm.Data["X-Frame-Options"] != "DENY" || cm.Data[spec.HSTS] != "max-age=0" {
			t.Errorf("data %v", cm.Data)
		}
		if ing.Annotations[AnnotationLimitRPS] != "200" {
			t.Errorf("annotations %v", ing.Annotations)
		}
	})

	t.Run("sus propias anotaciones ganan", func(t *testing.T) {
		objs := render(t, `services:
  - name: web
    port: 8080
    domain: tienda.example.com
    ingress:
      annotations: { nginx.ingress.kubernetes.io/limit-rps: "7" }
security:
  rateLimit: { remove: true, why: "la limita su propio servidor" }
`, con)
		if got := objs.Ingresses[0].Annotations[AnnotationLimitRPS]; got != "7" {
			t.Errorf("limit-rps = %q", got)
		}
		objs = render(t, base+"security:\n  rateLimit: { remove: true, why: \"la limita su propio servidor\" }\n", con)
		if got, ok := objs.Ingresses[0].Annotations[AnnotationLimitRPS]; ok {
			t.Errorf("limit off, still %q", got)
		}
	})

	t.Run("sin certificado no hay HSTS", func(t *testing.T) {
		opt := con
		opt.ClusterIssuer = ""
		cm := render(t, base, opt).ConfigMaps[0]
		if _, ok := cm.Data[spec.HSTS]; ok {
			t.Errorf("HSTS over plain HTTP: %v", cm.Data)
		}
	})
}
