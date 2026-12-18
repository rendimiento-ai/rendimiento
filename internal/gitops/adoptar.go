package gitops

// Adopting what runs and git does not describe (encargo 162, GitOps 6/7).
// It reuses the app's own adoption: when rendimiento.yaml names a job or a
// service like an object rendimiento did not make, the controller takes
// that object over in place (controller.adoptInPlace). So adopting is a
// pull request that adds the entry to rendimiento.yaml; merging it and the
// release that follows is what adopts. Nothing here touches the cluster.
//
// What goes in the entry is what the object says, never a secret: an env
// value that looks like one, or whose name does, is left out and named in
// the pull request for a person to move to secretEnv.

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"
	"sigs.k8s.io/yaml"

	"github.com/rendimiento-ai/rendimiento/internal/motor"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/tachar"
)

// ErrYaDescrito: rendimiento.yaml already has an entry with that name.
var ErrYaDescrito = errors.New("rendimiento.yaml already has an entry with that name")

// Adopcion is the entry adopting an object adds to rendimiento.yaml, and
// what it left out for a person to finish.
type Adopcion struct {
	Job      *spec.Job
	Servicio *spec.Service
	// Fuera are what was left out, one line each, for the pull request.
	Fuera []string
}

// Nombre is the entry's name.
func (a Adopcion) Nombre() string {
	if a.Job != nil {
		return a.Job.Name
	}
	if a.Servicio != nil {
		return a.Servicio.Name
	}
	return ""
}

var nombreSecreto = regexp.MustCompile(`(?i)(pass|secret|token|key|credential|private|auth|cert|dsn|session)`)

// pareceSecreto reports whether an env variable may hold a credential.
func pareceSecreto(name, value string) bool {
	return nombreSecreto.MatchString(name) || tachar.Parece(name+"="+value) || (strings.Contains(value, "://") && strings.Contains(value, "@"))
}

// variables turns a container's env into plain values, values from Secret
// keys and whole Secrets; what cannot be said (a value that looks secret,
// one from a ConfigMap or a field) goes to fuera.
func variables(c corev1.Container) (env, secretEnv map[string]string, secrets, fuera []string) {
	for _, e := range c.Env {
		switch {
		case e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil:
			if secretEnv == nil {
				secretEnv = map[string]string{}
			}
			secretEnv[e.Name] = e.ValueFrom.SecretKeyRef.Name + "/" + e.ValueFrom.SecretKeyRef.Key
		case e.ValueFrom != nil:
			fuera = append(fuera, fmt.Sprintf("the variable %s comes from a ConfigMap or a field: set it by hand", e.Name))
		case pareceSecreto(e.Name, e.Value):
			fuera = append(fuera, fmt.Sprintf("the variable %s may hold a secret: put it in a Secret and name it in secretEnv", e.Name))
		default:
			if env == nil {
				env = map[string]string{}
			}
			env[e.Name] = e.Value
		}
	}
	for _, f := range c.EnvFrom {
		switch {
		case f.SecretRef != nil:
			secrets = append(secrets, f.SecretRef.Name)
		case f.ConfigMapRef != nil:
			fuera = append(fuera, fmt.Sprintf("the ConfigMap %s loads its variables: add them by hand", f.ConfigMapRef.Name))
		}
	}
	return env, secretEnv, secrets, fuera
}

func unContenedor(pod corev1.PodSpec, fuera *[]string) (corev1.Container, error) {
	if len(pod.Containers) == 0 {
		return corev1.Container{}, errors.New("it has no container")
	}
	if len(pod.Containers) > 1 {
		*fuera = append(*fuera, fmt.Sprintf("it has %d containers; only the first, %s, is described", len(pod.Containers), pod.Containers[0].Name))
	}
	if len(pod.InitContainers) > 0 {
		*fuera = append(*fuera, "its init containers are not described")
	}
	if len(pod.Volumes) > 0 {
		*fuera = append(*fuera, "its volumes are not described")
	}
	return pod.Containers[0], nil
}

// AdoptarCronJob is the job that describes a CronJob.
func AdoptarCronJob(cj *batchv1.CronJob) (Adopcion, error) {
	var a Adopcion
	c, err := unContenedor(cj.Spec.JobTemplate.Spec.Template.Spec, &a.Fuera)
	if err != nil {
		return a, err
	}
	j := &spec.Job{Name: cj.Name, Schedule: cj.Spec.Schedule, Image: c.Image, Command: c.Command, Args: c.Args}
	if cj.Spec.TimeZone != nil {
		j.TimeZone = *cj.Spec.TimeZone
	}
	if d := cj.Spec.JobTemplate.Spec.ActiveDeadlineSeconds; d != nil {
		j.Timeout = int(*d)
	}
	var fuera []string
	j.Env, j.SecretEnv, j.Secrets, fuera = variables(c)
	a.Fuera = append(a.Fuera, fuera...)
	a.Job = j
	return a, nil
}

// AdoptarDeployment is the service that describes a Deployment.
func AdoptarDeployment(d *appsv1.Deployment) (Adopcion, error) {
	var a Adopcion
	c, err := unContenedor(d.Spec.Template.Spec, &a.Fuera)
	if err != nil {
		return a, err
	}
	s := &spec.Service{Name: d.Name, Image: c.Image}
	for _, p := range c.Ports {
		if p.Protocol == "" || p.Protocol == corev1.ProtocolTCP {
			s.Port = int(p.ContainerPort)
			break
		}
	}
	if d.Spec.Replicas != nil {
		s.Replicas = int(*d.Spec.Replicas)
	}
	if len(c.Command) > 0 || len(c.Args) > 0 {
		a.Fuera = append(a.Fuera, "its command and arguments are not described: a service runs its image's own")
	}
	var fuera []string
	s.Env, s.SecretEnv, s.Secrets, fuera = variables(c)
	a.Fuera = append(a.Fuera, fuera...)
	a.Servicio = s
	return a, nil
}

var noNombre = regexp.MustCompile(`[^a-z0-9-]+`)

// AdoptarContenedor is the service that describes a container of no
// project. Its variables are named, never copied: a container keeps them
// as plain values, and one may be a password.
func AdoptarContenedor(nombre string, f motor.Forma) (Adopcion, error) {
	if f.Imagen == "" {
		return Adopcion{}, errors.New("the container has no image")
	}
	n := strings.Trim(noNombre.ReplaceAllString(strings.ToLower(nombre), "-"), "-")
	if n == "" {
		n = "servicio"
	}
	s := &spec.Service{Name: n, Image: f.Imagen}
	if len(f.Puertos) > 0 {
		s.Port = f.Puertos[0]
	}
	a := Adopcion{Servicio: s}
	if len(f.Variables) > 0 {
		vs := append([]string{}, f.Variables...)
		sort.Strings(vs)
		a.Fuera = append(a.Fuera, "its variables, by name only (values are never copied): "+strings.Join(vs, ", "))
	}
	a.Fuera = append(a.Fuera, fmt.Sprintf("rendimiento makes its own container on deploy: remove %s once the new one runs", nombre))
	return a, nil
}

// AgregarAlSpec adds the adoption's entry to rendimiento.yaml, keeping its
// comments and order; an entry with the same name already there is
// ErrYaDescrito.
func AgregarAlSpec(raw []byte, a Adopcion) ([]byte, error) {
	campo, entrada := "", any(nil)
	switch {
	case a.Job != nil:
		campo, entrada = "jobs", a.Job
	case a.Servicio != nil:
		campo, entrada = "services", a.Servicio
	default:
		return nil, errors.New("nothing to add")
	}
	doc, err := kyaml.Parse(string(raw))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", spec.FileName, err)
	}
	lista, err := doc.Pipe(kyaml.LookupCreate(kyaml.SequenceNode, campo))
	if err != nil {
		return nil, fmt.Errorf("reading %s's %s: %w", spec.FileName, campo, err)
	}
	items, err := lista.Elements()
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if n := it.Field("name"); n != nil && strings.TrimSpace(n.Value.YNode().Value) == a.Nombre() {
			return nil, ErrYaDescrito
		}
	}
	out, err := yaml.Marshal(entrada)
	if err != nil {
		return nil, err
	}
	nodo, err := kyaml.Parse(string(out))
	if err != nil {
		return nil, err
	}
	if err := lista.PipeE(kyaml.Append(nodo.YNode())); err != nil {
		return nil, err
	}
	s, err := doc.String()
	if err != nil {
		return nil, err
	}
	// The result must still be a valid rendimiento.yaml.
	if _, err := spec.Parse([]byte(s)); err != nil {
		return nil, fmt.Errorf("the adopted %s would not be valid: %w", spec.FileName, err)
	}
	return []byte(s), nil
}
