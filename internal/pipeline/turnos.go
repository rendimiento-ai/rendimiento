package pipeline

import (
	"container/heap"
	"context"
	"sync"
	"time"
)


// turnos are the Runner's MAX_PARALLEL_STEPS slots. A free slot goes to the
// step waiting with the highest priority, not to whichever got to it
// first: a deploy's step before a branch's, then the step with the most
// work behind it (its rank, see rangos), then the one that has waited
// longest. A step that has waited more than envejece goes before all of
// them, oldest first, so a branch's step of low rank is never left
// waiting for ever behind a stream of deploys.
type turnos struct {
	mu    sync.Mutex
	cap   int
	enUso int
	prio  filaPrio // waiting steps, by priority
	edad  filaEdad // the same steps, by arrival
	seq   uint64
	// envejece is how long a step waits before it goes first anyway.
	envejece time.Duration
	ahora    func() time.Time
}

// envejecimiento is how long a step waits for a slot before it goes ahead
// of every step that came after it, deploy or not.
const envejecimiento = 10 * time.Minute

func nuevosTurnos(n int) *turnos {
	if n < 1 {
		n = 1
	}
	return &turnos{cap: n, envejece: envejecimiento, ahora: time.Now}
}

const (
	fuera    = iota // neither waiting nor holding a slot
	enFila          // waiting for a slot
	conTurno        // holding a slot
)

// lugar is one step's place among the Runner's slots. It keeps its
// priority and the time it first asked, so a step that gives its slot back
// while it waits for room (the taquilla) asks again from where it was.
type lugar struct {
	t       *turnos
	deploy  bool
	rango   time.Duration
	llegada time.Time
	seq     uint64
	estado  int
	iPrio   int
	iEdad   int
	listo   chan struct{} // closed when the slot is given to it
}

// lugar returns a step's place, not yet waiting.
func (t *turnos) lugar(deploy bool, rango time.Duration) *lugar {
	return &lugar{t: t, deploy: deploy, rango: rango, iPrio: -1, iEdad: -1}
}

// formar puts the places in line (those neither in line nor holding a
// slot), all at once, and then hands out what slots are free.
func (t *turnos) formar(ls ...*lugar) {
	if len(ls) == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, l := range ls {
		l.formarBloqueado()
	}
	t.repartir()
}

func (l *lugar) formarBloqueado() {
	t := l.t
	if l.estado != fuera {
		return
	}
	if l.llegada.IsZero() {
		l.llegada = t.ahora()
		t.seq++
		l.seq = t.seq
	}
	l.estado = enFila
	l.listo = make(chan struct{})
	heap.Push(&t.prio, l)
	heap.Push(&t.edad, l)
}

// Volver waits for a slot (putting l in line if it is not), and returns
// with it held, or with ctx's error and none.
func (l *lugar) Volver(ctx context.Context) error {
	t := l.t
	t.mu.Lock()
	l.formarBloqueado()
	t.repartir()
	if l.estado == conTurno {
		t.mu.Unlock()
		return nil
	}
	listo := l.listo
	t.mu.Unlock()
	select {
	case <-listo:
		return nil
	case <-ctx.Done():
		// It may have got the slot meanwhile: it gives it back.
		l.Soltar()
		return ctx.Err()
	}
}

// Soltar leaves the line, or gives the slot back (once); the slot goes to
// the next step.
func (l *lugar) Soltar() {
	t := l.t
	t.mu.Lock()
	defer t.mu.Unlock()
	switch l.estado {
	case enFila:
		heap.Remove(&t.prio, l.iPrio)
		heap.Remove(&t.edad, l.iEdad)
	case conTurno:
		t.enUso--
	}
	l.estado = fuera
	t.repartir()
}

// tiene says whether l holds a slot.
func (l *lugar) tiene() bool {
	l.t.mu.Lock()
	defer l.t.mu.Unlock()
	return l.estado == conTurno
}

// repartir hands the free slots out; t.mu is held.
func (t *turnos) repartir() {
	for t.enUso < t.cap && t.prio.Len() > 0 {
		sig := t.prio[0]
		if viejo := t.edad[0]; t.ahora().Sub(viejo.llegada) >= t.envejece {
			sig = viejo
		}
		heap.Remove(&t.prio, sig.iPrio)
		heap.Remove(&t.edad, sig.iEdad)
		sig.estado = conTurno
		t.enUso++
		close(sig.listo)
	}
}

// ocupados is how many slots are held.
func (t *turnos) ocupados() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.enUso
}

// antes says whether a goes before b: a deploy's step first, then the
// higher rank, then the one that came first.
func antes(a, b *lugar) bool {
	if a.deploy != b.deploy {
		return a.deploy
	}
	if a.rango != b.rango {
		return a.rango > b.rango
	}
	return a.seq < b.seq
}

type filaPrio []*lugar

func (f filaPrio) Len() int           { return len(f) }
func (f filaPrio) Less(i, j int) bool { return antes(f[i], f[j]) }
func (f filaPrio) Swap(i, j int) {
	f[i], f[j] = f[j], f[i]
	f[i].iPrio, f[j].iPrio = i, j
}
func (f *filaPrio) Push(x any) { l := x.(*lugar); l.iPrio = len(*f); *f = append(*f, l) }
func (f *filaPrio) Pop() any {
	old := *f
	l := old[len(old)-1]
	old[len(old)-1] = nil
	*f = old[:len(old)-1]
	l.iPrio = -1
	return l
}

type filaEdad []*lugar

func (f filaEdad) Len() int           { return len(f) }
func (f filaEdad) Less(i, j int) bool { return f[i].seq < f[j].seq }
func (f filaEdad) Swap(i, j int) {
	f[i], f[j] = f[j], f[i]
	f[i].iEdad, f[j].iEdad = i, j
}
func (f *filaEdad) Push(x any) { l := x.(*lugar); l.iEdad = len(*f); *f = append(*f, l) }
func (f *filaEdad) Pop() any {
	old := *f
	l := old[len(old)-1]
	old[len(old)-1] = nil
	*f = old[:len(old)-1]
	l.iEdad = -1
	return l
}

// --8<-- [start:rangos]

// rangos is each step's upward rank, as in HEFT (Topcuoglu, Hariri and Wu,
// IEEE TPDS 13(3), 2002): its expected duration plus the highest rank among
// the steps that depend on it, that is, how long the run has still to go
// from it on its longest path. Steps with no history count as mediana (one
// minute when the app has none: the rank is then the length of the chain).
// O(V+E); steps is a valid DAG (validate).
func rangos(steps []Step, dur map[string]time.Duration, mediana time.Duration) map[string]time.Duration {
	if mediana <= 0 {
		mediana = time.Minute
	}
	dependientes := map[string][]string{}
	for _, s := range steps {
		for _, d := range s.DependsOn {
			dependientes[d] = append(dependientes[d], s.ID)
		}
	}
	rango := make(map[string]time.Duration, len(steps))
	var calcular func(id string) time.Duration
	calcular = func(id string) time.Duration {
		if r, ok := rango[id]; ok {
			return r
		}
		var mayor time.Duration
		for _, d := range dependientes[id] {
			mayor = max(mayor, calcular(d))
		}
		propia, ok := dur[id]
		if !ok || propia <= 0 {
			propia = mediana
		}
		rango[id] = propia + mayor
		return rango[id]
	}
	for _, s := range steps {
		calcular(s.ID)
	}
	return rango
}

// --8<-- [end:rangos]
