package gitops

import (
	"errors"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/rendimiento-ai/rendimiento/internal/motor"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

const specTienda = `# La tienda.
services:
  - name: web # la página
    port: 8080
jobs:
  - name: reporte
    schedule: "0 6 * * *"
    service: web
    command: ["./reporte"]
`

// A CronJob made by hand becomes a job of rendimiento.yaml with its
// schedule, image and command; plain values stay, values from Secret keys
// go to secretEnv by name, and a value that looks like a password is left
// out and named. The file keeps its comments, and adopting the same name
// twice is refused.
func TestAdoptarCronJob(t *testing.T) {
	tz, deadline := "America/Mexico_City", int64(600)
	c := corev1.Container{Name: "c", Image: "busybox:1.36", Command: []string{"sh", "-c", "rm -rf /tmp/*"},
		Env: []corev1.EnvVar{
			{Name: "DIAS", Value: "7"},
			{Name: "DB_PASSWORD", Value: "hunter2"},
			{Name: "TOKEN_API", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{Name: "api"}, Key: "token"}}},
		}}
	cj := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: "limpieza"}}
	cj.Spec.Schedule, cj.Spec.TimeZone = "0 3 * * *", &tz
	cj.Spec.JobTemplate.Spec.ActiveDeadlineSeconds = &deadline
	cj.Spec.JobTemplate.Spec.Template.Spec.Containers = []corev1.Container{c}
	a, err := AdoptarCronJob(cj)
	if err != nil {
		t.Fatal(err)
	}
	j := a.Job
	if j.Name != "limpieza" || j.Schedule != "0 3 * * *" || j.TimeZone != tz || j.Image != "busybox:1.36" || j.Timeout != 600 ||
		j.Env["DIAS"] != "7" || j.SecretEnv["TOKEN_API"] != "api/token" || j.Env["DB_PASSWORD"] != "" {
		t.Fatalf("job %+v", j)
	}
	if len(a.Fuera) != 1 || !strings.Contains(a.Fuera[0], "DB_PASSWORD") {
		t.Fatalf("left out %v", a.Fuera)
	}
	out, err := AgregarAlSpec([]byte(specTienda), a)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "hunter2") {
		t.Fatalf("copied a password:\n%s", s)
	}
	for _, want := range []string{"# La tienda.", "# la página", "name: reporte", "name: limpieza", "schedule: 0 3 * * *"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	sp, err := spec.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(sp.Jobs) != 2 || sp.Jobs[1].Name != "limpieza" || len(sp.Services) != 1 {
		t.Fatalf("spec %+v", sp)
	}
	if _, err := AgregarAlSpec(out, a); !errors.Is(err, ErrYaDescrito) {
		t.Fatalf("adopted twice: %v", err)
	}
}

// A Deployment becomes a service with its image, first TCP port and
// replicas; a file with no services list gets one.
func TestAdoptarDeployment(t *testing.T) {
	n := int32(2)
	d := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "whois"}, Spec: appsv1.DeploymentSpec{Replicas: &n,
		Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "w", Image: "registry.example.com/whois:3",
			Ports: []corev1.ContainerPort{{ContainerPort: 43, Protocol: corev1.ProtocolUDP}, {ContainerPort: 8043}}}}}}}}
	a, err := AdoptarDeployment(d)
	if err != nil {
		t.Fatal(err)
	}
	if s := a.Servicio; s.Name != "whois" || s.Port != 8043 || s.Replicas != 2 || s.Image != "registry.example.com/whois:3" {
		t.Fatalf("service %+v", s)
	}
	out, err := AgregarAlSpec([]byte("jobs:\n  - name: x\n    schedule: \"@daily\"\n    image: busybox\n"), a)
	if err != nil {
		t.Fatal(err)
	}
	if sp, err := spec.Parse(out); err != nil || len(sp.Services) != 1 || sp.Services[0].Name != "whois" {
		t.Fatalf("spec %+v, %v\n%s", sp, err, out)
	}
}

// A container of no project becomes a service with its image and port;
// its variables are named, never copied.
func TestAdoptarContenedor(t *testing.T) {
	a, err := AdoptarContenedor("Redis_Viejo", motor.Forma{Imagen: "redis:6.2.6", Puertos: []int{6379}, Variables: []string{"REDIS_PASSWORD"}})
	if err != nil {
		t.Fatal(err)
	}
	if s := a.Servicio; s.Name != "redis-viejo" || s.Port != 6379 || len(s.Env) != 0 {
		t.Fatalf("service %+v", s)
	}
	if !strings.Contains(strings.Join(a.Fuera, "\n"), "REDIS_PASSWORD") {
		t.Fatalf("left out %v", a.Fuera)
	}
}
