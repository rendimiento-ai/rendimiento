package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

// The evaluator (encargo 125), without a database: who, what, where,
// conditions and time; the first rule that matches decides.
func TestReglasEvaluador(t *testing.T) {
	llave := SujetoLlave(7)
	lunes10 := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC) // a Monday
	sabado := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	noche := time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC)
	retry := PermisoConsulta{Sujeto: llave, Permiso: PermEffects, App: "tienda", Accion: "retry:12", Rama: "feature/encargo-9-x", Ahora: lunes10}
	restart := PermisoConsulta{Sujeto: llave, Permiso: PermEffects, App: "tienda", Accion: "restart:web", Ahora: lunes10}
	leer := PermisoConsulta{Sujeto: SujetoCoder, Permiso: PermPlatformRead, App: "tienda", Ahora: lunes10}
	propia := Hechos{RamaPropia: true, CargoAbierto: true, Persona: "ana", Grupos: []string{"Operaciones"}}
	regla := func(f func(*PermisoRegla)) PermisoRegla {
		r := PermisoRegla{Nombre: "r", QuienTipo: ReglaTodos, Efecto: EfectoPermitir, Personas: 1, Activa: true, HoraDesde: -1, HoraHasta: -1}
		f(&r)
		return r
	}
	en := map[string]time.Time{"fin de semana": sabado, "cruza la medianoche": noche}
	for _, c := range []struct {
		name string
		r    PermisoRegla
		c    PermisoConsulta
		h    Hechos
		want bool
	}{
		{"todos", regla(func(*PermisoRegla) {}), retry, Hechos{}, true},
		{"apagada", regla(func(r *PermisoRegla) { r.Activa = false }), retry, Hechos{}, false},
		{"agentes: una llave no", regla(func(r *PermisoRegla) { r.QuienTipo = ReglaAgentes }), retry, Hechos{}, false},
		{"agentes: el de código sí", regla(func(r *PermisoRegla) { r.QuienTipo = ReglaAgentes }), leer, Hechos{}, true},
		{"llaves", regla(func(r *PermisoRegla) { r.QuienTipo = ReglaLlaves }), retry, Hechos{}, true},
		{"esa llave", regla(func(r *PermisoRegla) { r.QuienTipo, r.Quien = ReglaSujeto, llave }), retry, Hechos{}, true},
		{"otra llave", regla(func(r *PermisoRegla) { r.QuienTipo, r.Quien = ReglaSujeto, SujetoLlave(8) }), retry, Hechos{}, false},
		{"persona", regla(func(r *PermisoRegla) { r.QuienTipo, r.Quien = ReglaPersona, "Ana" }), retry, propia, true},
		{"otra persona", regla(func(r *PermisoRegla) { r.QuienTipo, r.Quien = ReglaPersona, "luis" }), retry, propia, false},
		{"grupo", regla(func(r *PermisoRegla) { r.QuienTipo, r.Quien = ReglaGrupo, "operaciones" }), retry, propia, true},
		{"sin grupo", regla(func(r *PermisoRegla) { r.QuienTipo, r.Quien = ReglaGrupo, "operaciones" }), retry, Hechos{}, false},
		{"la acción", regla(func(r *PermisoRegla) { r.Acciones = []string{AccReintentar} }), retry, Hechos{}, true},
		{"otra acción", regla(func(r *PermisoRegla) { r.Acciones = []string{AccReintentar} }), restart, Hechos{}, false},
		{"grupo efectos", regla(func(r *PermisoRegla) { r.Acciones = []string{AccGrupoEfectos} }), restart, Hechos{}, true},
		{"grupo efectos: una lectura no", regla(func(r *PermisoRegla) { r.Acciones = []string{AccGrupoEfectos} }), leer, Hechos{}, false},
		{"grupo lecturas", regla(func(r *PermisoRegla) { r.Acciones = []string{AccGrupoLecturas} }), leer, Hechos{}, true},
		{"app con patrón", regla(func(r *PermisoRegla) { r.Apps = []string{"tien*"} }), retry, Hechos{}, true},
		{"otra app", regla(func(r *PermisoRegla) { r.Apps = []string{"blog"} }), retry, Hechos{}, false},
		{"rama con patrón", regla(func(r *PermisoRegla) { r.Ramas = []string{"feature/**"} }), retry, Hechos{}, true},
		{"otra rama", regla(func(r *PermisoRegla) { r.Ramas = []string{"fix/**"} }), retry, Hechos{}, false},
		{"rama sin rama", regla(func(r *PermisoRegla) { r.Ramas = []string{"**"} }), restart, Hechos{}, false},
		{"cargo abierto", regla(func(r *PermisoRegla) { r.Cargo = true }), retry, propia, true},
		{"sin cargo", regla(func(r *PermisoRegla) { r.Cargo = true }), retry, Hechos{}, false},
		{"rama propia", regla(func(r *PermisoRegla) { r.RamaPropia = true }), retry, propia, true},
		{"rama ajena", regla(func(r *PermisoRegla) { r.RamaPropia = true }), retry, Hechos{}, false},
		{"rama propia sin rama", regla(func(r *PermisoRegla) { r.RamaPropia = true }), restart, propia, false},
		{"entre semana", regla(func(r *PermisoRegla) { r.Dias = []int{1, 2, 3, 4, 5} }), retry, Hechos{}, true},
		{"fin de semana", regla(func(r *PermisoRegla) { r.Dias = []int{1, 2, 3, 4, 5} }), retry, Hechos{}, false},
		{"en horario", regla(func(r *PermisoRegla) { r.HoraDesde, r.HoraHasta = 9, 18 }), retry, Hechos{}, true},
		{"cruza la medianoche", regla(func(r *PermisoRegla) { r.HoraDesde, r.HoraHasta = 22, 6 }), retry, Hechos{}, true},
		{"fuera de horario", regla(func(r *PermisoRegla) { r.HoraDesde, r.HoraHasta = 22, 6 }), retry, Hechos{}, false},
		{"zona horaria", regla(func(r *PermisoRegla) { r.HoraDesde, r.HoraHasta, r.Zona = 4, 6, "America/Mexico_City" }), retry, Hechos{}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			q := c.c
			if at, ok := en[c.name]; ok {
				q.Ahora = at
			}
			if got := c.r.Coincide(q, c.h); got != c.want {
				t.Fatalf("Coincide = %v, want %v", got, c.want)
			}
		})
	}
	// The first that matches decides; none, nil.
	reglas := []PermisoRegla{
		regla(func(r *PermisoRegla) {
			r.Nombre, r.Acciones, r.RamaPropia = "reintentar su rama", []string{AccReintentar}, true
		}),
		regla(func(r *PermisoRegla) {
			r.Nombre, r.Acciones, r.Efecto = "nada de efectos", []string{AccGrupoEfectos}, EfectoNegar
		}),
	}
	if r := EvaluarReglas(reglas, retry, propia); r == nil || r.Nombre != "reintentar su rama" {
		t.Fatalf("own branch: %+v", r)
	}
	if r := EvaluarReglas(reglas, retry, Hechos{}); r == nil || r.Nombre != "nada de efectos" {
		t.Fatalf("another branch: %+v", r)
	}
	if r := EvaluarReglas(reglas, leer, propia); r != nil {
		t.Fatalf("a read: %+v", r)
	}
}

// What a rule may not be.
func TestReglasNormalizar(t *testing.T) {
	ok := func() PermisoRegla {
		return PermisoRegla{Nombre: "x", QuienTipo: ReglaTodos, Efecto: EfectoPedir, Personas: 2, Activa: true, HoraDesde: -1, HoraHasta: -1}
	}
	if r := ok(); r.Normalizar() != nil {
		t.Fatal("a good rule")
	}
	for name, f := range map[string]func(*PermisoRegla){
		"sin nombre":    func(r *PermisoRegla) { r.Nombre = " " },
		"quién raro":    func(r *PermisoRegla) { r.QuienTipo = "nadie" },
		"persona vacía": func(r *PermisoRegla) { r.QuienTipo = ReglaPersona },
		"acción rara":   func(r *PermisoRegla) { r.Acciones = []string{"borrar_todo"} },
		"día 7":         func(r *PermisoRegla) { r.Dias = []int{7} },
		"hora 25":       func(r *PermisoRegla) { r.HoraDesde, r.HoraHasta = 1, 25 },
		"solo desde":    func(r *PermisoRegla) { r.HoraDesde = 3 },
		"zona rara":     func(r *PermisoRegla) { r.Zona = "Luna/Mar" },
		"tres personas": func(r *PermisoRegla) { r.Personas = 3 },
		"efecto raro":   func(r *PermisoRegla) { r.Efecto = "quizá" },
		"rama inválida": func(r *PermisoRegla) { r.Ramas = []string{"[a"} },
	} {
		r := ok()
		f(&r)
		if err := r.Normalizar(); !errors.Is(err, ErrRegla) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// With no rules, the decisions are today's and say the default rule; with
// the encargo's example rule, retrying the key's own branch passes without
// asking, restarting still asks, and the simulator shows both.
func TestReglasEjemplo(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	k, err := s.CreateAgentKey(ctx, DefaultOrg, "Duet", "h-reglas", RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	sujeto := SujetoLlave(k.ID)
	cargo, err := s.TakeCargo(ctx, k.ID, "probar las reglas")
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.CreateEncargo(ctx, Encargo{Title: "Reglas", App: "reglas-tienda", CreatedBy: "p0dxD"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.TakeEncargo(ctx, e.ID, k.ID, cargo.ID, "Duet"); err != nil {
		t.Fatal(err)
	}
	suya := fmt.Sprintf("feature/encargo-%d-reglas", e.ID)
	// Effects off by default; asked for this key, as the encargo's example.
	if err := s.SetPermiso(ctx, DefaultOrg, sujeto, Permiso{Permiso: PermEffects, Modo: ModoAsk}, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	decide := func(accion, rama string) Decision {
		t.Helper()
		d, err := s.PermisoDecideCon(ctx, PermisoConsulta{OrgID: DefaultOrg, Sujeto: sujeto, Permiso: PermEffects, App: "reglas-tienda", Accion: accion, Rama: rama})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, a := range []string{"retry:1", "restart:web"} {
		if d := decide(a, suya); d.Modo != ModoAsk || d.Regla == nil || !d.Regla.Omision || d.Personas != 1 {
			t.Fatalf("%s by default: %+v", a, d)
		}
	}
	r, err := s.GuardarPermisoRegla(ctx, DefaultOrg, PermisoRegla{Nombre: "Reintentar su propia rama", Porque: "es su trabajo",
		QuienTipo: ReglaLlaves, Acciones: []string{AccReintentar}, RamaPropia: true, Efecto: EfectoPermitir, Activa: true, HoraDesde: -1, HoraHasta: -1}, "p0dxD")
	if err != nil {
		t.Fatal(err)
	}
	if d := decide("retry:1", suya); d.Modo != ModoAlways || d.Regla == nil || d.Regla.ID != r.ID {
		t.Fatalf("retry of its own branch: %+v", d)
	}
	if d := decide("retry:1", "feature/encargo-99999-otra"); d.Modo != ModoAsk || !d.Regla.Omision {
		t.Fatalf("retry of another branch: %+v", d)
	}
	if d := decide("restart:web", ""); d.Modo != ModoAsk || !d.Regla.Omision {
		t.Fatalf("restart: %+v", d)
	}
	sim, err := s.PermisoSimular(ctx, DefaultOrg, sujeto, "reglas-tienda", suya, 0)
	if err != nil {
		t.Fatal(err)
	}
	efecto := map[string]PermisoSimulado{}
	for _, x := range sim {
		efecto[x.Accion] = x
	}
	if x := efecto[AccReintentar]; x.Efecto != EfectoPermitir || x.Regla == nil || x.Regla.Nombre != r.Nombre {
		t.Fatalf("simulator, retry: %+v", x)
	}
	if x := efecto[AccReiniciar]; x.Efecto != EfectoPedir || x.Regla == nil || !x.Regla.Omision {
		t.Fatalf("simulator, restart: %+v", x)
	}
	// A deny says which rule; it never touches what the platform's agents do.
	if _, err := s.GuardarPermisoRegla(ctx, DefaultOrg, PermisoRegla{Orden: 1, Nombre: "Nada de reinicios", QuienTipo: ReglaLlaves,
		Acciones: []string{AccReiniciar}, Efecto: EfectoNegar, Activa: true, HoraDesde: -1, HoraHasta: -1}, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	if d := decide("restart:web", ""); d.Modo != ModoOff || d.Regla == nil || d.Regla.Nombre != "Nada de reinicios" {
		t.Fatalf("denied restart: %+v", d)
	}
	if d, _ := s.PermisoDecide(ctx, DefaultOrg, SujetoCoder, PermEffects, "reglas-tienda", "restart:web", e.ID); d.Modo != ModoOff || !d.Regla.Omision {
		t.Fatalf("the coding agent: %+v", d)
	}
	// Taking the rule away goes back to the default.
	if err := s.BorrarPermisoRegla(ctx, DefaultOrg, r.ID); err != nil {
		t.Fatal(err)
	}
	if d := decide("retry:1", suya); d.Modo != ModoAsk || !d.Regla.Omision {
		t.Fatalf("after the rule went: %+v", d)
	}
}

// A rule by group reads the groups kept at sign-in of who made the key; a
// rule that asks two people grants only on the second person's yes.
func TestReglasGrupoYDosPersonas(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	k, err := s.CreateAgentKey(ctx, DefaultOrg, "Duet", "h-dos", RoleCollaborator, nil, "ana", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	sujeto := SujetoLlave(k.ID)
	if err := s.SetPermiso(ctx, DefaultOrg, sujeto, Permiso{Permiso: PermEffects, Modo: ModoAsk}, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	if err := s.GuardarGrupos(ctx, DefaultOrg, "Ana", []string{"Operaciones", "operaciones", ""}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GuardarPermisoRegla(ctx, DefaultOrg, PermisoRegla{Nombre: "Reinicios con dos", QuienTipo: ReglaGrupo, Quien: "operaciones",
		Acciones: []string{AccReiniciar}, Efecto: EfectoPedir, Personas: 2, Activa: true, HoraDesde: -1, HoraHasta: -1}, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	d, err := s.PermisoDecide(ctx, DefaultOrg, sujeto, PermEffects, "dos-tienda", "restart:web", 0)
	if err != nil || d.Modo != ModoAsk || d.Personas != 2 || d.Regla == nil || d.Regla.Nombre != "Reinicios con dos" {
		t.Fatalf("by group: %+v (%v)", d, err)
	}
	p, err := s.PedirPermiso(ctx, PermisoPedido{OrgID: DefaultOrg, Sujeto: sujeto, Permiso: PermEffects, App: "dos-tienda", Accion: "restart:web",
		Que: "reiniciar web", AskedBy: "Duet", Personas: d.Personas, Regla: d.Regla.Nombre})
	if err != nil || p.Personas != 2 || p.Regla != "Reinicios con dos" {
		t.Fatalf("the request: %+v (%v)", p, err)
	}
	p, dado, err := s.ResponderPermiso(ctx, p.ID, DefaultOrg, AlcanceOnce, "luis")
	if err != nil || dado != nil || p.AnsweredAt != nil || len(p.Sies) != 1 {
		t.Fatalf("the first yes: %+v %+v (%v)", p, dado, err)
	}
	if _, _, err := s.ResponderPermiso(ctx, p.ID, DefaultOrg, AlcanceOnce, "Luis"); !errors.Is(err, ErrYaDijoSi) {
		t.Fatalf("the same person twice: %v", err)
	}
	if d, _ := s.PermisoDecide(ctx, DefaultOrg, sujeto, PermEffects, "dos-tienda", "restart:web", 0); d.Dado != nil {
		t.Fatalf("given after one yes: %+v", d)
	}
	p, dado, err = s.ResponderPermiso(ctx, p.ID, DefaultOrg, AlcanceOnce, "marta")
	if err != nil || dado == nil || p.AnsweredAt == nil {
		t.Fatalf("the second yes: %+v %+v (%v)", p, dado, err)
	}
	if d, _ := s.PermisoDecide(ctx, DefaultOrg, sujeto, PermEffects, "dos-tienda", "restart:web", 0); d.Dado == nil {
		t.Fatalf("given after two: %+v", d)
	}
	// Another person's key is not in the group.
	k2, err := s.CreateAgentKey(ctx, DefaultOrg, "Otra", "h-dos2", RoleCollaborator, nil, "luis", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if d, _ := s.PermisoDecide(ctx, DefaultOrg, SujetoLlave(k2.ID), PermEffects, "dos-tienda", "restart:web", 0); d.Modo != ModoOff || !d.Regla.Omision {
		t.Fatalf("not in the group: %+v", d)
	}
}
