package render

import (
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// Telemetry is where observed services send their traces (an OpenTelemetry
// collector) and the agents that instrument them without code changes.
type Telemetry struct {
	// Endpoint is the collector's OTLP/HTTP address
	// (http://collector.observa.svc.cluster.local:4318); empty turns
	// tracing off for every app.
	Endpoint string
	// SampleRatio is the share of traces kept, "0.25" by default.
	SampleRatio string
	// Agents are the auto-instrumentation images by language (java, node,
	// python); a language without one only gets the OTEL_* variables.
	Agents map[string]string
}

// DefaultAgents are the OpenTelemetry auto-instrumentation images, built
// for arm64 and amd64.
// Renovate keeps them up to date (renovate.json): each is written whole, so
// its pattern finds them.
func DefaultAgents() map[string]string {
	return map[string]string{
		"java":   "ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-java:2.34.0",
		"node":   "ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-nodejs:0.84.1",
		"python": "ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-python:0.67b1-1",
	}
}

// agent is how one language's agent is copied into the pod and loaded.
type agent struct {
	copy string // shell command run in the agent image
	env  string // variable that loads it
	load string // its value; appended to the app's own value
	sep  string // between the app's value and ours
}

const agentDir = "/otel-auto-instrumentation"

// Java's agent goes in JDK_JAVA_OPTIONS, which the java launcher (Java 9
// and later) reads besides JAVA_TOOL_OPTIONS: an image's own
// JAVA_TOOL_OPTIONS (its ENV, which a container variable would replace,
// not join) keeps its memory and GC options.
var agents = map[string]agent{
	"java":   {copy: "cp /javaagent.jar " + agentDir + "/javaagent.jar", env: "JDK_JAVA_OPTIONS", load: "-javaagent:" + agentDir + "/javaagent.jar", sep: " "},
	"node":   {copy: "cp -r /autoinstrumentation/. " + agentDir, env: "NODE_OPTIONS", load: "--require " + agentDir + "/autoinstrumentation.js", sep: " "},
	"python": {copy: pythonCopy, env: "PYTHONPATH", load: agentDir + "/rendimiento", sep: ":"},
}

// Python's agent is loaded by a sitecustomize of rendimiento's own, not the
// agent's: the upstream one goes first in PYTHONPATH with the agent's whole
// folder, whose opentelemetry, protobuf or wrapt then hide the app's own.
// A newer opentelemetry-api in the app (with fastapi's, say) failed to
// import names the agent's older one lacks, and every release of the app
// was rolled back (encargo 140). Ours puts the agent's folder at the end of
// sys.path, so the app's packages win and the agent only adds what the app
// lacks, and an agent that cannot load leaves a line, not a dead app.
// The agent's SDK must still match the app's API (an SDK 1.45 does not load
// with an API 1.46): the line says both versions, so it is plain that the
// agent's image (DefaultAgents, kept up to date by Renovate) is behind.
const pythonCopy = "cp -r /autoinstrumentation/. " + agentDir + " && mkdir -p " + agentDir + "/rendimiento && cat > " + agentDir + "/rendimiento/sitecustomize.py <<'PY'\n" + pythonLoader + "PY\n"

// pythonLoader is that sitecustomize.py. The agent's folder is the parent
// of its own, so a test can lay it anywhere.
const pythonLoader = `# rendimiento: loads the OpenTelemetry agent after the app's own packages.
import os
import sys

_aqui = os.path.dirname(os.path.abspath(__file__))
_agente = os.path.dirname(_aqui)
# A Python this one starts does not load it again, as with the agent's own.
_ruta = os.environ.get("PYTHONPATH")
if _ruta is not None:
    os.environ["PYTHONPATH"] = os.pathsep.join(p for p in _ruta.split(os.pathsep) if p and os.path.abspath(p) != _aqui)
if _agente not in sys.path:
    sys.path.append(_agente)


def _version(nombre, ruta=None):
    try:
        from importlib import metadata
        if ruta is None:
            return metadata.version(nombre)
        for d in metadata.distributions(path=[ruta]):
            if (d.metadata["Name"] or "").lower().replace("_", "-") == nombre:
                return d.version
    except Exception:
        pass
    return "?"


def _aviso(por_que):
    sys.stderr.write("rendimiento: the OpenTelemetry agent did not load; the app runs without traces (%s; the app's opentelemetry-api %s, the agent's %s)\n"
                     % (por_que, _version("opentelemetry-api"), _version("opentelemetry-api", _agente)))


try:
    from opentelemetry.instrumentation.auto_instrumentation import initialize
    initialize()
except Exception as e:  # traces are never worth the app
    _aviso(repr(e))
else:
    # The agent logs its own failures and goes on: see that it set a tracer.
    if os.environ.get("OTEL_TRACES_EXPORTER", "otlp") != "none":
        try:
            from opentelemetry import trace
            if type(trace.get_tracer_provider()).__name__ == "ProxyTracerProvider":
                _aviso("it set no tracer")
        except Exception as e:
            _aviso(repr(e))
`

// observe makes a Deployment send traces: the OTEL_* variables every SDK
// reads (the service is named app/service, the node ID on the Universe
// map) and, for Java, Node and Python, an init container that copies the
// agent into a shared folder plus the variable that loads it. imageEnv is
// the ENV the service's image sets (Input.ImageEnv): a container variable
// replaces the image's, so when the image sets the agent's variable
// (NODE_OPTIONS=--max-old-space-size=256, say) its value goes first.
func observe(d *appsv1.Deployment, app string, svc spec.Service, t Telemetry, imageEnv map[string]string) {
	pod := &d.Spec.Template.Spec
	c := &pod.Containers[0]
	ratio := t.SampleRatio
	if ratio == "" {
		ratio = "0.25"
	}
	vars := []corev1.EnvVar{
		{Name: "OTEL_SERVICE_NAME", Value: app + "/" + svc.Name},
		{Name: "OTEL_RESOURCE_ATTRIBUTES", Value: "service.namespace=" + app + ",rendimiento.app=" + app + ",rendimiento.service=" + svc.Name},
		{Name: "OTEL_EXPORTER_OTLP_ENDPOINT", Value: t.Endpoint},
		{Name: "OTEL_EXPORTER_OTLP_PROTOCOL", Value: "http/protobuf"},
		{Name: "OTEL_TRACES_EXPORTER", Value: "otlp"},
		// The collector turns traces into the map's numbers; the agents'
		// own metrics and logs would only cost memory.
		{Name: "OTEL_METRICS_EXPORTER", Value: "none"},
		{Name: "OTEL_LOGS_EXPORTER", Value: "none"},
		{Name: "OTEL_TRACES_SAMPLER", Value: "parentbased_traceidratio"},
		{Name: "OTEL_TRACES_SAMPLER_ARG", Value: ratio},
	}
	for _, v := range vars {
		setEnv(c, v.Name, v.Value, false, "")
	}
	a, ok := agents[svc.Language]
	image := t.Agents[svc.Language]
	if !ok || image == "" || svc.Image != "" {
		return // a ready-made image or a language without an agent: variables only
	}
	pod.Volumes = append(pod.Volumes, corev1.Volume{Name: "otel-agent", VolumeSource: corev1.VolumeSource{
		EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: ptr(resource.MustParse("200Mi"))},
	}})
	mount := corev1.VolumeMount{Name: "otel-agent", MountPath: agentDir}
	pod.InitContainers = append(pod.InitContainers, corev1.Container{
		Name:            "otel-agent",
		Image:           image,
		ImagePullPolicy: corev1.PullIfNotPresent,
		Command:         []string{"sh", "-c", a.copy},
		VolumeMounts:    []corev1.VolumeMount{mount},
		Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("32Mi")},
			Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("128Mi")},
		},
		SecurityContext: c.SecurityContext,
	})
	mount.ReadOnly = true
	c.VolumeMounts = append(c.VolumeMounts, mount)
	if v := imageEnv[a.env]; v != "" && !hasEnv(c, a.env) {
		c.Env = append(c.Env, corev1.EnvVar{Name: a.env, Value: v})
	}
	setEnv(c, a.env, a.load, true, a.sep)
}

func hasEnv(c *corev1.Container, name string) bool {
	for _, e := range c.Env {
		if e.Name == name {
			return true
		}
	}
	return false
}

// setEnv sets a container variable. When the app already sets it, the
// app's value wins, unless join is true: then ours is appended to it with
// sep (NODE_OPTIONS, JDK_JAVA_OPTIONS and PYTHONPATH can hold several).
func setEnv(c *corev1.Container, name, value string, join bool, sep string) {
	for i, e := range c.Env {
		if e.Name != name {
			continue
		}
		switch {
		case !join || e.ValueFrom != nil || strings.Contains(e.Value, value):
		case e.Value == "":
			c.Env[i].Value = value
		default:
			c.Env[i].Value = e.Value + sep + value
		}
		return
	}
	c.Env = append(c.Env, corev1.EnvVar{Name: name, Value: value})
}
