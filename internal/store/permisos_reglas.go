package store

// Permissions by rules (encargo 125): finer or wider than each agent's
// modes, for people's keys and for agents, with the why. A rule says who
// (every subject, the platform's agents, every MCP key, one subject, the
// keys of one person or of one group of the sign-in provider), which
// actions, on what (apps, branch patterns), when (an open cargo, the
// branch of its own encargo, days and hours) and its effect: permitir,
// pedir (to one or two people) or negar. As the policies of encargo 116,
// the first rule that matches decides; when none does, each agent's modes
// decide as they did before rules, and that is said too: «the default
// rule». Every answer that says no or asks says which rule decided.

import (
	"context"
	"errors"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// The actions a rule is about, one per thing an agent reads or does that a
// permission covers. Each one belongs to one permission.
const (
	AccLeerPlataforma = "leer_plataforma"      // runs, step logs, slow requests, the app's status
	AccLeerInfra      = "leer_infra"           // the app's pods, events, logs, rollout
	AccLeerCopias     = "leer_copias"          // the preview copies
	AccCorrerComandos = "correr_comandos"      // the coding agent's sandbox
	AccCorrerRama     = "correr_rama"          // run a branch (again)
	AccReintentar     = "reintentar_ejecucion" // retry a run
	AccReiniciar      = "reiniciar_servicio"   // restart a service
	AccRehacerCopia   = "rehacer_copia"        // remake a preview copy
	AccRetener        = "retener_dependencia"  // hold or lift a dependency (a branch with its Renovate rule)
	AccPedirPaso      = "pedir_paso"           // run a step on demand
	AccOtroEfecto     = "otro_efecto"          // any other action with effect
	AccGrupoLecturas  = "lecturas"             // in a rule: every read
	AccGrupoEfectos   = "efectos"              // in a rule: every action with effect
)

// AccionInfo is an action: its permission, and whether it has effect.
type AccionInfo struct {
	ID      string `json:"id"`
	Permiso string `json:"permiso"`
	Efecto  bool   `json:"efecto"`
}

// AccionesPermiso are the actions, in the order the page lists them.
var AccionesPermiso = []AccionInfo{
	{AccLeerPlataforma, PermPlatformRead, false},
	{AccLeerInfra, PermInfraRead, false},
	{AccLeerCopias, PermCopiesRead, false},
	{AccCorrerComandos, PermSandbox, false},
	{AccCorrerRama, PermEffects, true},
	{AccReintentar, PermEffects, true},
	{AccReiniciar, PermEffects, true},
	{AccRehacerCopia, PermEffects, true},
	{AccRetener, PermEffects, true},
	{AccPedirPaso, PermEffects, true},
	{AccOtroEfecto, PermEffects, true},
}

// accionInfo is an action's info (ok false for one that is not).
func accionInfo(id string) (AccionInfo, bool) {
	for _, a := range AccionesPermiso {
		if a.ID == id {
			return a, true
		}
	}
	return AccionInfo{}, false
}

// AccionDe is the action of a permission's use: for effects, read from the
// exact action the tools ask with (rerun:<branch>, retry:<run>,
// restart:<service>, remake:<pull>, retener:, levantar:, lista:, paso:).
func AccionDe(permiso, accion string) string {
	switch permiso {
	case PermPlatformRead:
		return AccLeerPlataforma
	case PermInfraRead:
		return AccLeerInfra
	case PermCopiesRead:
		return AccLeerCopias
	case PermSandbox:
		return AccCorrerComandos
	case PermEffects:
		pre, _, _ := strings.Cut(accion, ":")
		switch pre {
		case "rerun":
			return AccCorrerRama
		case "retry":
			return AccReintentar
		case "restart":
			return AccReiniciar
		case "remake":
			return AccRehacerCopia
		case "retener", "levantar":
			return AccRetener
		case "lista", "paso":
			return AccPedirPaso
		}
		return AccOtroEfecto
	}
	return ""
}

// The kinds of «who» of a rule.
const (
	ReglaTodos   = "todos"   // every subject
	ReglaAgentes = "agentes" // the platform's agents
	ReglaLlaves  = "llaves"  // every MCP key
	ReglaSujeto  = "sujeto"  // one subject (an agent's id, or mcp:<key>)
	ReglaPersona = "persona" // the keys a person made
	ReglaGrupo   = "grupo"   // the keys of the people of a group (at their last sign-in)
)

// The effects of a rule.
const (
	EfectoPermitir = "permitir"
	EfectoPedir    = "pedir"
	EfectoNegar    = "negar"
)

// PermisoRegla is one rule.
type PermisoRegla struct {
	ID     int64  `json:"id"`
	Orden  int    `json:"orden"`
	Nombre string `json:"nombre"`
	// Porque is the why, in the words of whoever wrote it: every answer
	// the rule decides says it.
	Porque    string   `json:"porque"`
	QuienTipo string   `json:"quienTipo"`
	Quien     string   `json:"quien"`
	Acciones  []string `json:"acciones"`
	Apps      []string `json:"apps"`
	Ramas     []string `json:"ramas"`
	// Cargo: only with an open cargo (a key), or while it works on an
	// encargo (an agent). RamaPropia: only on the branch of its own open
	// encargo.
	Cargo      bool `json:"cargo"`
	RamaPropia bool `json:"ramaPropia"`
	// Dias are the days it holds (0 Sunday … 6 Saturday; none: every day);
	// HoraDesde and HoraHasta the hours (from, until; -1: all day), in Zona
	// (an IANA zone; UTC when empty). From 22 until 6 crosses midnight.
	Dias      []int  `json:"dias"`
	HoraDesde int    `json:"horaDesde"`
	HoraHasta int    `json:"horaHasta"`
	Zona      string `json:"zona"`
	Efecto    string `json:"efecto"`
	// Personas is how many different people a pedir rule asks (1 or 2).
	Personas  int       `json:"personas"`
	Activa    bool      `json:"activa"`
	CreatedBy string    `json:"createdBy,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedBy string    `json:"updatedBy,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ReglaRef says which rule decided: one written (ID > 0) or the default
// one, which is a subject's mode for a permission (Omision).
type ReglaRef struct {
	ID      int64  `json:"id,omitempty"`
	Nombre  string `json:"nombre,omitempty"`
	Porque  string `json:"porque,omitempty"`
	Omision bool   `json:"omision,omitempty"`
	// For the default rule: the permission and its mode.
	Permiso string `json:"permiso,omitempty"`
	Modo    string `json:"modo,omitempty"`
}

// Es is the rule in Spanish words, for the agents' answers.
func (r *ReglaRef) Es() string {
	if r == nil {
		return ""
	}
	if r.Omision {
		return "la regla por omisión (el modo «" + r.Modo + "» de " + r.Permiso + " en IA → Agentes)"
	}
	s := "la regla «" + r.Nombre + "» (" + strconv.FormatInt(r.ID, 10) + ")"
	if r.Porque != "" {
		s += ", porque «" + r.Porque + "»"
	}
	return s
}

// En is the rule in English words, for the coding agent's model.
func (r *ReglaRef) En() string {
	if r == nil {
		return ""
	}
	if r.Omision {
		return "the default rule (the «" + r.Modo + "» mode of " + r.Permiso + " on AI → Agents)"
	}
	s := "rule «" + r.Nombre + "» (#" + strconv.FormatInt(r.ID, 10) + ")"
	if r.Porque != "" {
		s += ", because «" + r.Porque + "»"
	}
	return s
}

// Ref is a written rule as a reference.
func (r PermisoRegla) Ref() *ReglaRef {
	return &ReglaRef{ID: r.ID, Nombre: r.Nombre, Porque: r.Porque}
}

// ErrRegla is a rule that cannot be: what is wrong is in the message.
var ErrRegla = errors.New("not a valid rule")

type reglaError string

func (e reglaError) Error() string { return string(e) }
func (e reglaError) Unwrap() error { return ErrRegla }

// Normalizar cleans a rule and says what is wrong with it, if anything.
func (r *PermisoRegla) Normalizar() error {
	r.Nombre = strings.TrimSpace(r.Nombre)
	r.Porque = strings.TrimSpace(r.Porque)
	r.Quien = strings.TrimSpace(r.Quien)
	r.Zona = strings.TrimSpace(r.Zona)
	limpia := func(xs []string) []string {
		out := []string{}
		for _, x := range xs {
			if x = strings.TrimSpace(x); x != "" && !slices.Contains(out, x) {
				out = append(out, x)
			}
		}
		return out
	}
	r.Acciones, r.Apps, r.Ramas = limpia(r.Acciones), limpia(r.Apps), limpia(r.Ramas)
	switch {
	case r.Nombre == "":
		return reglaError("a rule needs a name")
	case len(r.Nombre) > 120 || len(r.Porque) > 1000:
		return reglaError("the name or the why is too long")
	case len(r.Acciones) > 20 || len(r.Apps) > 100 || len(r.Ramas) > 50:
		return reglaError("too many actions, apps or branches")
	}
	switch r.QuienTipo {
	case ReglaTodos, ReglaAgentes, ReglaLlaves:
		r.Quien = ""
	case ReglaSujeto:
		if !SujetoValido(r.Quien) {
			return reglaError("who: not one of the platform's agents nor a key")
		}
	case ReglaPersona, ReglaGrupo:
		if r.Quien == "" {
			return reglaError("who: name the person or the group")
		}
	default:
		return reglaError("who: everyone, the agents, the keys, one agent or key, a person or a group")
	}
	for _, a := range r.Acciones {
		if _, ok := accionInfo(a); !ok && a != AccGrupoLecturas && a != AccGrupoEfectos {
			return reglaError("not an action: " + a)
		}
	}
	for _, p := range r.Ramas {
		if _, err := path.Match(strings.ReplaceAll(p, "**", "*"), ""); err != nil {
			return reglaError("not a branch pattern: " + p)
		}
	}
	for _, p := range r.Apps {
		if _, err := path.Match(p, ""); err != nil {
			return reglaError("not an app pattern: " + p)
		}
	}
	slices.Sort(r.Dias)
	r.Dias = slices.Compact(r.Dias)
	for _, d := range r.Dias {
		if d < 0 || d > 6 {
			return reglaError("days go from 0 (Sunday) to 6 (Saturday)")
		}
	}
	if r.Dias == nil {
		r.Dias = []int{}
	}
	if (r.HoraDesde < 0) != (r.HoraHasta < 0) || r.HoraDesde > 23 || r.HoraHasta > 24 {
		return reglaError("hours: from and until, 0 to 24, or neither")
	}
	if r.HoraDesde < 0 {
		r.HoraDesde, r.HoraHasta = -1, -1
	}
	if r.Zona != "" {
		if _, err := time.LoadLocation(r.Zona); err != nil {
			return reglaError("not a time zone: " + r.Zona)
		}
	}
	switch r.Efecto {
	case EfectoPermitir, EfectoNegar:
		r.Personas = 1
	case EfectoPedir:
		if r.Personas == 0 {
			r.Personas = 1
		}
		if r.Personas != 1 && r.Personas != 2 {
			return reglaError("a rule asks one or two people")
		}
	default:
		return reglaError("the effect is allow, ask or deny")
	}
	return nil
}

// Hechos are what a rule's conditions need to know about the subject:
// whose key it is and their groups, whether it has an open cargo, and
// whether the branch is its own encargo's.
type Hechos struct {
	Persona      string
	Grupos       []string
	CargoAbierto bool
	RamaPropia   bool
}

// PermisoConsulta is one question: may this subject use this permission,
// for this exact action, on this app (and branch), now?
type PermisoConsulta struct {
	OrgID     int64
	Sujeto    string
	Permiso   string
	App       string
	Accion    string
	EncargoID int64
	// Rama is the branch the action is about, when it is about one (a run
	// to retry, a branch to run).
	Rama  string
	Ahora time.Time
}

// Coincide says whether a rule matches a question, with what is known
// about its subject.
func (r PermisoRegla) Coincide(c PermisoConsulta, h Hechos) bool {
	if !r.Activa {
		return false
	}
	switch r.QuienTipo {
	case ReglaTodos:
	case ReglaAgentes:
		if !slices.Contains(SujetosPlataforma, c.Sujeto) {
			return false
		}
	case ReglaLlaves:
		if LlaveDeSujeto(c.Sujeto) == 0 {
			return false
		}
	case ReglaSujeto:
		if !strings.EqualFold(r.Quien, c.Sujeto) {
			return false
		}
	case ReglaPersona:
		if h.Persona == "" || !strings.EqualFold(r.Quien, h.Persona) {
			return false
		}
	case ReglaGrupo:
		if !slices.ContainsFunc(h.Grupos, func(g string) bool { return strings.EqualFold(g, r.Quien) }) {
			return false
		}
	default:
		return false
	}
	accion := AccionDe(c.Permiso, c.Accion)
	if len(r.Acciones) > 0 && !slices.ContainsFunc(r.Acciones, func(a string) bool {
		info, _ := accionInfo(accion)
		return a == accion || (a == AccGrupoEfectos && info.Efecto) || (a == AccGrupoLecturas && accion != "" && !info.Efecto)
	}) {
		return false
	}
	if len(r.Apps) > 0 && !slices.ContainsFunc(r.Apps, func(p string) bool {
		ok, _ := path.Match(strings.ToLower(p), strings.ToLower(c.App))
		return ok
	}) {
		return false
	}
	if len(r.Ramas) > 0 && (c.Rama == "" || !slices.ContainsFunc(r.Ramas, func(p string) bool { return spec.MatchFile(p, c.Rama) })) {
		return false
	}
	if r.Cargo && !h.CargoAbierto {
		return false
	}
	if r.RamaPropia && (c.Rama == "" || !h.RamaPropia) {
		return false
	}
	return r.enHorario(c.Ahora)
}

// enHorario says whether a moment is within the rule's days and hours.
func (r PermisoRegla) enHorario(t time.Time) bool {
	if len(r.Dias) == 0 && r.HoraDesde < 0 {
		return true
	}
	if t.IsZero() {
		t = time.Now()
	}
	loc := time.UTC
	if r.Zona != "" {
		if l, err := time.LoadLocation(r.Zona); err == nil {
			loc = l
		}
	}
	t = t.In(loc)
	if len(r.Dias) > 0 && !slices.Contains(r.Dias, int(t.Weekday())) {
		return false
	}
	if r.HoraDesde < 0 || r.HoraDesde == r.HoraHasta {
		return true
	}
	h := t.Hour()
	if r.HoraDesde < r.HoraHasta {
		return h >= r.HoraDesde && h < r.HoraHasta
	}
	return h >= r.HoraDesde || h < r.HoraHasta // crosses midnight
}

// EvaluarReglas is the first rule that matches (nil: none, and the
// subject's modes decide).
func EvaluarReglas(reglas []PermisoRegla, c PermisoConsulta, h Hechos) *PermisoRegla {
	for i := range reglas {
		if reglas[i].Coincide(c, h) {
			return &reglas[i]
		}
	}
	return nil
}

// ModoDeEfecto is the mode a rule's effect amounts to.
func ModoDeEfecto(efecto string) string {
	switch efecto {
	case EfectoPermitir:
		return ModoAlways
	case EfectoPedir:
		return ModoAsk
	}
	return ModoOff
}

// ---- kept ----

const reglaCols = `id, orden, nombre, porque, quien_tipo, quien, acciones, apps, ramas, cargo, rama_propia, dias, hora_desde, hora_hasta, zona,
	efecto, personas, activa, created_by, created_at, updated_by, updated_at`

func scanRegla(r pgx.Row) (PermisoRegla, error) {
	var x PermisoRegla
	var dias []int32
	err := r.Scan(&x.ID, &x.Orden, &x.Nombre, &x.Porque, &x.QuienTipo, &x.Quien, &x.Acciones, &x.Apps, &x.Ramas, &x.Cargo, &x.RamaPropia,
		&dias, &x.HoraDesde, &x.HoraHasta, &x.Zona, &x.Efecto, &x.Personas, &x.Activa, &x.CreatedBy, &x.CreatedAt, &x.UpdatedBy, &x.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, ErrNotFound
	}
	x.Dias = make([]int, 0, len(dias))
	for _, d := range dias {
		x.Dias = append(x.Dias, int(d))
	}
	return x, err
}

// PermisoReglas are an organization's rules, in the order they are tried.
func (s *Store) PermisoReglas(ctx context.Context, orgID int64) ([]PermisoRegla, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+reglaCols+` FROM permiso_reglas WHERE org_id = $1 ORDER BY orden, id`, orgOr(orgID))
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (PermisoRegla, error) { return scanRegla(r) })
	if out == nil {
		out = []PermisoRegla{}
	}
	return out, err
}

// PermisoRegla is one rule of an organization.
func (s *Store) PermisoRegla(ctx context.Context, orgID, id int64) (PermisoRegla, error) {
	return scanRegla(s.pool.QueryRow(ctx, `SELECT `+reglaCols+` FROM permiso_reglas WHERE org_id = $1 AND id = $2`, orgOr(orgID), id))
}

func dias32(d []int) []int32 {
	out := make([]int32, 0, len(d))
	for _, x := range d {
		out = append(out, int32(x))
	}
	return out
}

// GuardarPermisoRegla adds a rule (ID 0) or changes one, after Normalizar.
func (s *Store) GuardarPermisoRegla(ctx context.Context, orgID int64, r PermisoRegla, by string) (PermisoRegla, error) {
	if err := r.Normalizar(); err != nil {
		return PermisoRegla{}, err
	}
	org := orgOr(orgID)
	if r.ID == 0 {
		return scanRegla(s.pool.QueryRow(ctx, `INSERT INTO permiso_reglas (org_id, orden, nombre, porque, quien_tipo, quien, acciones, apps, ramas, cargo, rama_propia,
				dias, hora_desde, hora_hasta, zona, efecto, personas, activa, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $19) RETURNING `+reglaCols,
			org, r.Orden, r.Nombre, r.Porque, r.QuienTipo, r.Quien, r.Acciones, r.Apps, r.Ramas, r.Cargo, r.RamaPropia,
			dias32(r.Dias), r.HoraDesde, r.HoraHasta, r.Zona, r.Efecto, r.Personas, r.Activa, by))
	}
	return scanRegla(s.pool.QueryRow(ctx, `UPDATE permiso_reglas SET orden = $3, nombre = $4, porque = $5, quien_tipo = $6, quien = $7, acciones = $8,
			apps = $9, ramas = $10, cargo = $11, rama_propia = $12, dias = $13, hora_desde = $14, hora_hasta = $15, zona = $16, efecto = $17,
			personas = $18, activa = $19, updated_by = $20, updated_at = now()
		WHERE org_id = $1 AND id = $2 RETURNING `+reglaCols,
		org, r.ID, r.Orden, r.Nombre, r.Porque, r.QuienTipo, r.Quien, r.Acciones, r.Apps, r.Ramas, r.Cargo, r.RamaPropia,
		dias32(r.Dias), r.HoraDesde, r.HoraHasta, r.Zona, r.Efecto, r.Personas, r.Activa, by))
}

// BorrarPermisoRegla deletes a rule.
func (s *Store) BorrarPermisoRegla(ctx context.Context, orgID, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM permiso_reglas WHERE org_id = $1 AND id = $2`, orgOr(orgID), id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GuardarGrupos keeps the groups a person had at a sign-in through one of
// an organization's connections, for rules about a group.
func (s *Store) GuardarGrupos(ctx context.Context, orgID int64, login string, grupos []string) error {
	if grupos == nil {
		grupos = []string{}
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO persona_grupos (org_id, login, grupos, updated_at) VALUES ($1, lower($2), $3, now())
		ON CONFLICT (org_id, login) DO UPDATE SET grupos = $3, updated_at = now()`, orgOr(orgID), login, grupos)
	return err
}

// GruposDe are the groups a person had at their last sign-in through a
// connection (none when they never signed in through one).
func (s *Store) GruposDe(ctx context.Context, orgID int64, login string) ([]string, error) {
	var g []string
	err := s.pool.QueryRow(ctx, `SELECT grupos FROM persona_grupos WHERE org_id = $1 AND login = lower($2)`, orgOr(orgID), login).Scan(&g)
	if errors.Is(err, pgx.ErrNoRows) {
		return []string{}, nil
	}
	return g, err
}

// hechosPara is what the rules need to know about a question's subject,
// read only when some rule asks it.
func (s *Store) hechosPara(ctx context.Context, c PermisoConsulta, reglas []PermisoRegla) (Hechos, error) {
	var h Hechos
	var persona, cargo, propia bool
	for _, r := range reglas {
		if !r.Activa {
			continue
		}
		persona = persona || r.QuienTipo == ReglaPersona || r.QuienTipo == ReglaGrupo
		cargo = cargo || r.Cargo
		propia = propia || r.RamaPropia
	}
	key := LlaveDeSujeto(c.Sujeto)
	if persona && key > 0 {
		err := s.pool.QueryRow(ctx, `SELECT created_by FROM agent_keys WHERE id = $1`, key).Scan(&h.Persona)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return h, err
		}
		if h.Persona != "" {
			g, err := s.GruposDe(ctx, c.OrgID, h.Persona)
			if err != nil {
				return h, err
			}
			h.Grupos = g
		}
	}
	if cargo {
		if key > 0 {
			if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cargos WHERE key_id = $1 AND ended_at IS NULL)`, key).Scan(&h.CargoAbierto); err != nil {
				return h, err
			}
		} else {
			h.CargoAbierto = c.EncargoID > 0
		}
	}
	if propia && c.Rama != "" {
		n := EncargoOfBranch(c.Rama)
		switch {
		case n == 0:
		case key > 0:
			if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM encargos WHERE id = $1 AND key_id = $2 AND status IN ('taken', 'waiting', 'asking'))`,
				n, key).Scan(&h.RamaPropia); err != nil {
				return h, err
			}
		default:
			h.RamaPropia = c.EncargoID > 0 && n == c.EncargoID
		}
	}
	return h, nil
}

// PermisoSimulado is one row of the simulator: what a subject may do with
// one action on an app (and a branch) now, and which rule says so.
type PermisoSimulado struct {
	Accion  string `json:"accion"`
	Permiso string `json:"permiso"`
	// Efecto is permitir, pedir or negar, as it would go now; Dado says a
	// person's grant lets it without asking.
	Efecto   string    `json:"efecto"`
	Dado     bool      `json:"dado,omitempty"`
	Personas int       `json:"personas,omitempty"`
	Regla    *ReglaRef `json:"regla"`
	Fuera    bool      `json:"fuera,omitempty"`
}

// accionMuestra is the exact action the simulator asks with, for an action.
func accionMuestra(accion, rama string) string {
	switch accion {
	case AccCorrerRama:
		return "rerun:" + rama
	case AccReintentar:
		return "retry:0"
	case AccReiniciar:
		return "restart:"
	case AccRehacerCopia:
		return "remake:0"
	case AccRetener:
		return "retener:"
	case AccPedirPaso:
		return "paso:0:"
	}
	return ""
}

// PermisoSimular answers «what may this subject do?» on an app (and a
// branch, for the actions about one), every action with its rule.
func (s *Store) PermisoSimular(ctx context.Context, orgID int64, sujeto, app, rama string, encargoID int64) ([]PermisoSimulado, error) {
	out := []PermisoSimulado{}
	for _, a := range AccionesPermiso {
		if a.ID == AccCorrerComandos && sujeto != SujetoCoder {
			continue // only the coding agent has a sandbox here
		}
		r := ""
		if a.ID == AccCorrerRama || a.ID == AccReintentar {
			r = rama
		}
		d, err := s.PermisoDecideCon(ctx, PermisoConsulta{OrgID: orgID, Sujeto: sujeto, Permiso: a.Permiso, App: app,
			Accion: accionMuestra(a.ID, rama), EncargoID: encargoID, Rama: r, Ahora: time.Now()})
		if err != nil {
			return nil, err
		}
		row := PermisoSimulado{Accion: a.ID, Permiso: a.Permiso, Regla: d.Regla, Fuera: d.Fuera, Personas: d.Personas}
		switch {
		case d.Modo == ModoAlways:
			row.Efecto = EfectoPermitir
		case d.Modo == ModoAsk && d.Dado != nil:
			row.Efecto, row.Dado = EfectoPermitir, true
		case d.Modo == ModoAsk:
			row.Efecto = EfectoPedir
		default:
			row.Efecto = EfectoNegar
		}
		out = append(out, row)
	}
	return out, nil
}
