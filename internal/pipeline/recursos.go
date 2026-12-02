package pipeline

import (
	corev1 "k8s.io/api/core/v1"
)

// ---- what a pod asks for, counted once (Ruta 223, encargo 71) ----
//
// The taquilla (where a step fits) and the Environment page's measure
// (which nodes are busy) used to count a pod's requests each its own way:
// the measure only its containers, the taquilla its sidecars too but not
// what the sidecars started before an init container add to it. Both read
// Pide now, which counts as the scheduler does.

// Pide is what a pod asks the scheduler for, in milli-CPU and bytes, as
// Kubernetes counts it with sidecar containers (KEP-753): its containers
// and its sidecars (init containers that keep running) together, or, when
// more, an init container plus the sidecars started before it; and the
// pod's overhead on top.
func Pide(p *corev1.Pod) (cpu, mem int64) {
	req := func(c corev1.Container) (int64, int64) {
		r := c.Resources.Requests
		return r.Cpu().MilliValue(), r.Memory().Value()
	}
	for _, c := range p.Spec.Containers {
		a, b := req(c)
		cpu, mem = cpu+a, mem+b
	}
	var sideCPU, sideMem, initCPU, initMem int64
	for _, c := range p.Spec.InitContainers {
		a, b := req(c)
		if c.RestartPolicy != nil && *c.RestartPolicy == corev1.ContainerRestartPolicyAlways {
			cpu, mem = cpu+a, mem+b
			sideCPU, sideMem = sideCPU+a, sideMem+b
			a, b = sideCPU, sideMem
		} else {
			a, b = a+sideCPU, b+sideMem
		}
		initCPU, initMem = max(initCPU, a), max(initMem, b)
	}
	cpu, mem = max(cpu, initCPU), max(mem, initMem)
	if o := p.Spec.Overhead; o != nil {
		cpu += o.Cpu().MilliValue()
		mem += o.Memory().Value()
	}
	return cpu, mem
}

// NodoFijado is the node a pod is on, or, before the scheduler binds it,
// the one its required node affinity pins it to (every term asks for one
// and the same kubernetes.io/hostname, as the taquilla pins); "" when
// neither.
func NodoFijado(p *corev1.Pod) string {
	if p.Spec.NodeName != "" {
		return p.Spec.NodeName
	}
	a := p.Spec.Affinity
	if a == nil || a.NodeAffinity == nil || a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution == nil {
		return ""
	}
	nodo := ""
	terms := a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms
	for _, t := range terms {
		suyo := ""
		for _, e := range t.MatchExpressions {
			if e.Key == "kubernetes.io/hostname" && e.Operator == corev1.NodeSelectorOpIn && len(e.Values) == 1 {
				suyo = e.Values[0]
			}
		}
		if suyo == "" || (nodo != "" && suyo != nodo) {
			return ""
		}
		nodo = suyo
	}
	return nodo
}
