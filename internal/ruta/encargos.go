package ruta

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Encargos is where encargos live (the store): work asked of agents, with
// an owner and a life cycle.
type Encargos interface {
	CreateEncargo(ctx context.Context, e store.Encargo) (store.Encargo, error)
	Encargo(ctx context.Context, id int64) (store.Encargo, error)
	ListEncargos(ctx context.Context, orgID int64, openOnly bool, limit int) ([]store.Encargo, error)
	TakeEncargo(ctx context.Context, id, keyID, cargoID int64, who string) (store.Encargo, error)
	WaitEncargo(ctx context.Context, id, keyID, runID int64, who string) (store.Encargo, error)
	ResumeEncargo(ctx context.Context, id, keyID int64, who, note string) (store.Encargo, error)
	FrasesAMano(ctx context.Context, id, keyID int64, why map[int]string) error
	DeliverEncargo(ctx context.Context, id, keyID int64, who, result string, links []string) (store.Encargo, error)
	ReleaseEncargo(ctx context.Context, id, keyID int64, who, note string) (store.Encargo, error)
	// AvanceEncargo notes what the agent that has it did and does next.
	AvanceEncargo(ctx context.Context, id, keyID int64, who, note, rama string) (store.Encargo, error)
}

// topeEncargos, when the store has it, says how many of an app's encargos
// wait for a person and how many may: at the limit, encargo_tomar takes no
// more of that app, so agents work at the pace the person reviews (Ruta
// 272).
type topeEncargos interface {
	TopeDeApp(ctx context.Context, orgID int64, app string) (esperando, tope int, err error)
}

// Waits on a run: the default, and the longest one call may wait (the agent
// calls again to keep waiting). Under a minute, because MCP clients give up
// on a tool call after about that long (Claude Code does at 60 seconds):
// a longer wait came back to the agent as a timeout, not as an answer.
const (
	defaultWait = 45 * time.Second
	maxWait     = 50 * time.Second
)

// estados are the encargo states as agents read them.
var estados = map[string]string{
	store.EncargoPending: "pendiente", store.EncargoTaken: "tomado", store.EncargoWaiting: "esperando", store.EncargoAsking: "le pregunta a la persona",
	store.EncargoDelivered: "entregado", store.EncargoReviewed: "revisado", store.EncargoCancelled: "cancelado",
}

// rutas are who should do an encargo, as agents read it.
var rutas = map[string]string{store.RoutePlatform: "la IA de la plataforma", store.RouteLocal: "el agente de la persona"}

var sucesos = map[string]string{
	"created": "creado", "taken": "tomado", "waiting": "esperando", "resumed": "terminó la espera", "delivered": "entregado",
	"reviewed": "revisado", "routed": "encaminado", "estimate": "pidió estimarlo otra vez", "sent": "lo mandó al agente de código", "returned": "devuelto", "released": "soltado", "cancelled": "cancelado",
	"asked": "preguntó a la persona", "answered": "la persona contestó", "told": "la persona le dijo", "avance": "avance",
	"categoria": "cambió su categoría", "infra": "dijo que es de infraestructura", "frases": "cambió cómo sabrá que quedó",
}

// EncargoOut is an encargo as agents see it.
type EncargoOut struct {
	ID     int64  `json:"id"`
	Titulo string `json:"titulo"`
	Cuerpo string `json:"cuerpo,omitempty"`
	App    string `json:"app,omitempty"`
	// Infraestructura: it is of no app, but of the infrastructure; Repositorio
	// is where it is done (in encargo_leer and encargo_tomar), when an
	// administrator chose one.
	Infraestructura bool     `json:"infraestructura,omitempty"`
	Repositorio     string   `json:"repositorio,omitempty"`
	Categoria       string   `json:"categoria,omitempty"` // its main theme (store.Categorias)
	Ejecucion       *int64   `json:"ejecucion,omitempty"`
	Estado          string   `json:"estado"`
	CreadoPor       string   `json:"creado_por"`
	Agente          string   `json:"agente,omitempty"`
	EsperaA         *int64   `json:"espera_a,omitempty"`
	Resultado       string   `json:"resultado,omitempty"`
	Enlaces         []string `json:"enlaces,omitempty"`
	Comentario      string   `json:"comentario,omitempty"`
	// Rama is the branch to work on: fix/encargo-<n>-… for an encargo about
	// a failure, feature/encargo-<n>-… otherwise (store.RamaDeEncargo).
	Rama string `json:"rama,omitempty"`
	// Dificultad (1 a 10), Estimado (lo que gastaría la AI de la
	// plataforma) y Para (quién debería hacerlo: "la IA de la plataforma" o
	// "el agente de la persona"), del estimador.
	Dificultad  *int        `json:"dificultad,omitempty"`
	Estimado    string      `json:"estimado,omitempty"`
	Razon       string      `json:"razon,omitempty"`
	Para        string      `json:"para,omitempty"`
	Actualizado time.Time   `json:"actualizado"`
	Historia    []SucesoOut `json:"historia,omitempty"`
	// Comentarios: what people said about it, with agents' answers (in
	// encargo_leer and encargo_tomar).
	Comentarios []ComentarioOut `json:"comentarios,omitempty"`
	// AntesDeEmpezar, in encargo_tomar: the to-dos the encargo names that
	// look done already or another cargo has (Ruta 267).
	AntesDeEmpezar []AvisoOut `json:"antes_de_empezar,omitempty"`
	// Solto is why the last agent that gave it back stopped, and LaPersonaDijo
	// what people told it since, sending it again (store.Encargo.GaveBack).
	Solto         string   `json:"solto,omitempty"`
	LaPersonaDijo []string `json:"la_persona_dijo,omitempty"`
	// Choques: de uno entregado, si su rama entra limpia en main, con qué
	// otros encargos listos de su aplicación choca y en qué archivos, y su
	// turno para integrarlo (en encargo_leer y encargo_entregar).
	Choques *ChoquesOut `json:"choques,omitempty"`
	// Atraso: si su rama lleva días esperando y main avanzó, cuántos y qué
	// hacer (en encargo_leer).
	Atraso string `json:"atraso,omitempty"`
	// PuebloVivo, in encargo_tomar and encargo_leer of an open encargo: the
	// two questions of decision 319 to answer when starting and when
	// delivering (Ruta 320).
	PuebloVivo *PuebloVivoOut `json:"pueblo_vivo,omitempty"`
	// Aceptacion: cómo sabrá la persona que quedó, con lo que se sabe de
	// cada frase, y ComoProbarlo cómo se prueban (Ruta 294).
	Aceptacion   []FraseOut `json:"aceptacion,omitempty"`
	ComoProbarlo string     `json:"como_probarlo,omitempty"`
}

// SucesoOut is one step of an encargo's history.
type SucesoOut struct {
	Cuando time.Time `json:"cuando"`
	Quien  string    `json:"quien"`
	Que    string    `json:"que"`
	Nota   string    `json:"nota,omitempty"`
	// Rama: the branch an avance said it works on.
	Rama string `json:"rama,omitempty"`
}

func encargoOut(e store.Encargo, full bool) EncargoOut {
	o := EncargoOut{ID: e.ID, Titulo: e.Title, App: e.App, Infraestructura: e.Infra, Categoria: e.Categoria, Ejecucion: e.RunID, Estado: estados[e.Status], CreadoPor: e.CreatedBy,
		Agente: e.KeyName, EsperaA: e.WaitingRun, Resultado: e.Result, Enlaces: e.Links, Comentario: e.Comment, Actualizado: e.UpdatedAt,
		Dificultad: e.Difficulty, Razon: e.EstimateReason, Para: rutas[e.Route]}
	if e.EstimateMicros != nil {
		o.Estimado = fmt.Sprintf("$%.2f", float64(*e.EstimateMicros)/1e6)
	}
	if e.App != "" || e.Infra {
		o.Rama = store.RamaDeEncargo(e)
	}
	if full {
		o.Cuerpo = e.Body
		for _, l := range e.Log {
			o.Historia = append(o.Historia, SucesoOut{Cuando: l.At, Quien: l.Who, Que: sucesos[l.What], Nota: l.Note, Rama: l.Rama})
		}
		o.Solto, o.LaPersonaDijo = e.GaveBack()
		o.Aceptacion, o.ComoProbarlo = aceptacionOut(e)
	}
	return o
}

type encargosIn struct {
	Todos bool `json:"todos,omitempty" jsonschema:"también los revisados y cancelados"`
	// Categoria keeps only one category's (Ruta 277).
	Categoria string `json:"categoria,omitempty" jsonschema:"solo los de una categoría: seguridad, interfaz, confiabilidad, velocidad, infraestructura, integracion, agentes o libro; ninguna para los que no tienen"`
}

type encargosOut struct {
	Encargos []EncargoOut `json:"encargos"`
}

type encargoIn struct {
	ID int64 `json:"id" jsonschema:"el número del encargo"`
}

type crearEncargoIn struct {
	Titulo string `json:"titulo" jsonschema:"qué hay que hacer, corto"`
	Cuerpo string `json:"cuerpo,omitempty" jsonschema:"el detalle: qué se sabe, dónde mirar, cómo saber que quedó"`
	App    string `json:"app,omitempty" jsonschema:"la aplicación, si es de una"`
	// Categoria is its main theme ("" leaves it to the estimator).
	Categoria string `json:"categoria,omitempty" jsonschema:"su tema principal: seguridad, interfaz, confiabilidad, velocidad, infraestructura, integracion, agentes o libro; si se omite, la propone el estimador"`
	// ComoSabre is how the person will know it is done (Ruta 294).
	ComoSabre []string `json:"como_sabre,omitempty" jsonschema:"cómo sabrá la persona que quedó: hasta 8 frases cortas que se puedan comprobar, en sus palabras (Puedo pagar con tarjeta desde el teléfono)"`
}

type esperarIn struct {
	ID        int64 `json:"id" jsonschema:"el número del encargo"`
	Ejecucion int64 `json:"ejecucion" jsonschema:"la ejecución de CI a esperar"`
	Segundos  int   `json:"segundos,omitempty" jsonschema:"cuánto esperar como máximo, hasta 900 (300 si se omite)"`
}

type esperarOut struct {
	Terminada bool       `json:"terminada"`
	Ejecucion Corrida    `json:"ejecucion"`
	Encargo   EncargoOut `json:"encargo"`
	Nota      string     `json:"nota"`
	// ComentariosNuevos: people's comments on the encargo no agent has
	// answered, so one said while the agent works reaches it.
	ComentariosNuevos []ComentarioOut `json:"comentarios_nuevos,omitempty"`
	// PedidosRespondidos: the key's requests for permission a person
	// answered during the wait, which woke it (encargo 131).
	PedidosRespondidos []RespuestaOut `json:"pedidos_respondidos,omitempty"`
}

type entregarEncargoIn struct {
	ID        int64    `json:"id" jsonschema:"el número del encargo"`
	Resultado string   `json:"resultado" jsonschema:"qué cambió y cómo lo comprobó, y qué puede hacer la persona si falla (decisión 319); qué debe revisar"`
	Enlaces   []string `json:"enlaces,omitempty" jsonschema:"la rama, la ejecución, la solicitud de cambios"`
	// AMano are the phrases of aceptacion no test can prove.
	AMano []AManoIn `json:"a_mano,omitempty" jsonschema:"las frases de aceptacion que ninguna prueba puede comprobar, para que las vea la persona"`
}

type avanceIn struct {
	ID    int64  `json:"id" jsonschema:"el número del encargo"`
	Texto string `json:"texto" jsonschema:"en una o dos oraciones: qué hizo y qué sigue (al tomarlo, su plan y qué necesita entender o hacer la persona)"`
	Rama  string `json:"rama,omitempty" jsonschema:"la rama en que trabaja, si ya hay una"`
}

type soltarIn struct {
	ID     int64  `json:"id" jsonschema:"el número del encargo"`
	Motivo string `json:"motivo" jsonschema:"por qué lo suelta, para quien lo tome después"`
}

// addEncargoTools registers the encargo tools: reading them for any key;
// creating, taking, waiting, handing over and letting go for keys that
// write, inside a cargo.
func (s *Server) addEncargoTools(srv herramientas, write bool) {
	addTool(s, srv, &mcp.Tool{Name: "encargos_listar", Description: "Los encargos: trabajo que una persona (u otro agente) pidió. Los abiertos, o todos. Un encargo pendiente lo puede tomar usted con encargo_tomar."}, s.encargosListar)
	addTool(s, srv, &mcp.Tool{Name: "encargo_leer", Description: "Un encargo completo: lo que se pide, quién lo tiene, lo que se entregó, el comentario de la persona si lo devolvió, lo que comentaron de él (con las respuestas de los agentes) y su historia."}, s.encargoLeer)
	if !write {
		return
	}
	addTool(s, srv, &mcp.Tool{Name: "encargo_crear", Description: "Crea un encargo pendiente: algo que hay que hacer y que usted no va a hacer ahora (p. ej. una falla que encontró). Necesita un cargo abierto."}, s.encargoCrear)
	addTool(s, srv, &mcp.Tool{Name: "encargo_tomar", Description: "Toma un encargo pendiente: queda a su nombre y nadie más lo puede tomar. Trabaje en la rama que dice «rama» (fix/… para un arreglo, feature/… para algo nuevo), así rendimiento la reconoce, y entréguela con su enlace. En seguida deje un avance con su plan (encargo_avance), y otro cada 30 minutos o al cambiar de paso: las personas lo ven en la fila de la Ruta, y para entregar hace falta al menos uno. Si el encargo nombra pendientes que ya parecen hechos o que tiene otro agente, se lo dice en antes_de_empezar. En pueblo_vivo vienen las dos preguntas de la decisión 319: qué necesita entender o hacer la persona (dígalo en su plan) y qué contar al entregar. Necesita un cargo abierto."}, s.encargoTomar)
	addTool(s, srv, &mcp.Tool{Name: "encargo_avance", Description: "Cuenta cómo va su encargo, en una o dos oraciones: qué hizo y qué sigue (al tomarlo, su plan), y la rama si ya hay. Sale en su historia y en la fila de la Ruta, junto a lo que trabajan los demás agentes. Deje uno al tomarlo y otro cada 30 minutos o al cambiar de paso: sin noticias en 30 minutos la fila lo marca, y a la hora se le avisa a la persona. Las ejecuciones de su rama las anota rendimiento solo. Necesita un cargo abierto."}, s.encargoAvance)
	addTool(s, srv, &mcp.Tool{Name: "encargo_esperar", Description: "Espera a que termine una ejecución de CI de su encargo (hasta 50 segundos por llamada) y le dice cómo terminó. Si no terminó, vuelva a llamar. Úsela en vez de consultar una y otra vez."}, s.encargoEsperar)
	addTool(s, srv, &mcp.Tool{Name: "encargo_entregar", Description: "Entrega su encargo: qué cambió, cómo lo comprobó, qué puede hacer la persona si falla (decisión 319; en un cambio interno, la garantía que se conserva y su prueba), y los enlaces (rama, ejecución, solicitud de cambios). Si trae aceptacion, cada frase lleva su prueba, o va en a_mano con su motivo. La persona lo revisa o lo devuelve con un comentario. Hace falta haber dejado al menos un avance (encargo_avance)."}, s.encargoEntregar)
	addTool(s, srv, &mcp.Tool{Name: "encargo_soltar", Description: "Suelta un encargo que no puede terminar, con el motivo; vuelve a quedar pendiente para otro."}, s.encargoSoltar)
}

// encargoFor reads an encargo the key may see (its app, if any).
func (s *Server) encargoFor(ctx context.Context, k store.AgentKey, id int64) (store.Encargo, error) {
	e, err := s.Encargos.Encargo(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return e, fmt.Errorf("no existe el encargo %d", id)
	}
	if err == nil && e.OrgID != k.OrgID {
		return e, fmt.Errorf("no existe el encargo %d", id)
	}
	if err != nil {
		return e, err
	}
	if e.Infra && !k.AllowsEncargo(e) {
		return e, fmt.Errorf("el encargo %d es de infraestructura, y esta llave es solo de algunas aplicaciones", id)
	}
	if !k.AllowsEncargo(e) {
		return e, fmt.Errorf("esta llave no tiene acceso a la aplicación %s del encargo %d", e.App, id)
	}
	return e, nil
}

// stateErr explains a change the encargo's state does not allow.
func stateErr(e store.Encargo, k store.AgentKey, want string) error {
	switch {
	case e.KeyID != nil && *e.KeyID != k.ID && (e.Status == store.EncargoTaken || e.Status == store.EncargoWaiting):
		return fmt.Errorf("el encargo %d lo tiene %s", e.ID, e.KeyName)
	default:
		return fmt.Errorf("el encargo %d está %s; %s", e.ID, estados[e.Status], want)
	}
}

// repoInfra is the repository an encargo about the infrastructure is done in
// ("" for any other, or when nobody chose one).
func (s *Server) repoInfra(ctx context.Context, e store.Encargo) string {
	st, ok := s.Encargos.(interface {
		InfraRepoOf(ctx context.Context, orgID int64) (store.InfraRepo, error)
	})
	if !ok || !e.Infra {
		return ""
	}
	r, err := st.InfraRepoOf(ctx, e.OrgID)
	if err != nil {
		return ""
	}
	return r.Repo
}

// encargosListar (encargos_listar) lists encargos the key may see.
func (s *Server) encargosListar(ctx context.Context, k store.AgentKey, in encargosIn) (encargosOut, error) {
	cat, err := categoriaDe(in.Categoria, true)
	if err != nil {
		return encargosOut{}, err
	}
	n := 50
	if cat != nil {
		n = 200 // a category's: from more of them, up to 50
	}
	list, err := s.Encargos.ListEncargos(ctx, k.OrgID, !in.Todos, n)
	if err != nil {
		return encargosOut{}, err
	}
	out := encargosOut{Encargos: []EncargoOut{}}
	for _, e := range list {
		if cat != nil && (e.Categoria != *cat || len(out.Encargos) >= 50) {
			continue
		}
		if k.AllowsEncargo(e) {
			out.Encargos = append(out.Encargos, encargoOut(e, false))
		}
	}
	return out, nil
}

// encargoLeer (encargo_leer) is one encargo with its history.
func (s *Server) encargoLeer(ctx context.Context, k store.AgentKey, in encargoIn) (EncargoOut, error) {
	e, err := s.encargoFor(ctx, k, in.ID)
	if err != nil {
		return EncargoOut{}, err
	}
	out := encargoOut(e, true)
	out.Repositorio = s.repoInfra(ctx, e)
	out.Choques = s.choquesDe(ctx, k, e)
	out.Atraso = s.atrasoDe(ctx, k, e)
	out.PuebloVivo = puebloVivo(e)
	out.Comentarios, err = s.hiloEncargo(ctx, k, e.ID)
	return out, err
}

// encargoCrear (encargo_crear) leaves work for later, in the agent's cargo.
func (s *Server) encargoCrear(ctx context.Context, k store.AgentKey, in crearEncargoIn) (EncargoOut, error) {
	if _, err := s.cargoFor(ctx, k); err != nil {
		return EncargoOut{}, err
	}
	app := strings.TrimSpace(in.App)
	if app != "" {
		if _, err := s.appFor(ctx, k, app); err != nil {
			return EncargoOut{}, err
		}
	}
	if err := checkText(in.Titulo, in.Cuerpo, nil); err != nil {
		return EncargoOut{}, err
	}
	cat, err := categoriaDe(in.Categoria, false)
	if err != nil {
		return EncargoOut{}, err
	}
	frases, ok := store.LimpiarFrases(in.ComoSabre)
	if !ok {
		return EncargoOut{}, fmt.Errorf("como_sabre lleva hasta %d frases de hasta %d caracteres", store.MaxFrases, store.FraseMax)
	}
	if LooksSecret(strings.Join(frases, "\n")) {
		return EncargoOut{}, errSecret
	}
	e, err := s.Encargos.CreateEncargo(ctx, store.Encargo{Title: strings.TrimSpace(in.Titulo), Body: in.Cuerpo, App: app, CreatedBy: askedBy(k), ByAgent: true, OrgID: k.OrgID, Categoria: *cat, Acceptance: store.Frases(frases)})
	if err != nil {
		return EncargoOut{}, err
	}
	return encargoOut(e, true), nil
}

// askedBy names who asked for an encargo an agent created: the person who
// made the agent's key, through which agent ("p0dxD · Claude in main"),
// since a person often leaves work for agents from their own Claude Code or
// Codex.
func askedBy(k store.AgentKey) string {
	if k.CreatedBy == "" || k.CreatedBy == k.Name {
		return k.Name
	}
	return k.CreatedBy + " · " + k.Name
}

// encargoTomar (encargo_tomar) takes a pending encargo in the agent's cargo.
func (s *Server) encargoTomar(ctx context.Context, k store.AgentKey, in encargoIn) (EncargoOut, error) {
	c, err := s.cargoFor(ctx, k)
	if err != nil {
		return EncargoOut{}, err
	}
	e, err := s.encargoFor(ctx, k, in.ID)
	if err != nil {
		return EncargoOut{}, err
	}
	if t, ok := s.Encargos.(topeEncargos); ok && e.App != "" {
		esperando, tope, err := t.TopeDeApp(ctx, e.OrgID, e.App)
		if err != nil {
			return EncargoOut{}, err
		}
		if tope > 0 && esperando >= tope {
			return EncargoOut{}, fmt.Errorf("%s ya tiene %d entregas esperando a la persona (el tope es %d): espere a que integre o devuelva alguna, o tome un encargo de otra app", e.App, esperando, tope)
		}
	}
	taken, err := s.Encargos.TakeEncargo(ctx, e.ID, k.ID, c.ID, k.Name)
	if errors.Is(err, store.ErrEncargoState) {
		return EncargoOut{}, stateErr(e, k, "solo se toma uno pendiente")
	}
	if err != nil {
		return EncargoOut{}, err
	}
	out := encargoOut(taken, true)
	out.Repositorio = s.repoInfra(ctx, taken)
	out.PuebloVivo = puebloVivo(taken)
	if out.Comentarios, err = s.hiloEncargo(ctx, k, taken.ID); err != nil {
		return out, err
	}
	// The to-dos it names are this cargo's now; what is known of them is
	// said before the work starts. A help: a failure here never fails it.
	if refs := refsDe(taken.Title + "\n" + taken.Body); len(refs) > 0 {
		if _, err := s.Store.DeclararEntradas(ctx, c.ID, k.OrgID, refs); err != nil {
			s.Log.Warn("ruta: declare the encargo's to-dos", "encargo", taken.ID, "err", err)
		} else if as, err := s.antesDeEmpezar(ctx, k, c.ID, refs); err == nil {
			out.AntesDeEmpezar = conAviso(as)
		}
	}
	return out, nil
}

// mine checks the encargo is the agent's, taken or waiting.
func (s *Server) mine(ctx context.Context, k store.AgentKey, id int64) (store.Encargo, error) {
	if _, err := s.cargoFor(ctx, k); err != nil {
		return store.Encargo{}, err
	}
	e, err := s.encargoFor(ctx, k, id)
	if err != nil {
		return e, err
	}
	if e.KeyID == nil || *e.KeyID != k.ID || (e.Status != store.EncargoTaken && e.Status != store.EncargoWaiting) {
		return e, stateErr(e, k, "primero tómelo con encargo_tomar")
	}
	return e, nil
}

func finished(status string) bool {
	return status == store.RunSucceeded || status == store.RunFailed || status == store.RunCancelled
}

// encargoEsperar (encargo_esperar) waits for a run of the agent's encargo to
// finish, up to 50 seconds a call: the encargo shows it is waiting, and the
// run's end (from the platform's events) wakes the call.
func (s *Server) encargoEsperar(ctx context.Context, k store.AgentKey, in esperarIn) (esperarOut, error) {
	if s.Plataforma == nil {
		return esperarOut{}, errors.New("esperar necesita las herramientas de la plataforma")
	}
	e, err := s.mine(ctx, k, in.ID)
	if err != nil {
		return esperarOut{}, err
	}
	run, app, err := s.runFor(ctx, k, in.Ejecucion)
	if err != nil {
		return esperarOut{}, err
	}
	wait := defaultWait
	if in.Segundos > 0 {
		wait = min(time.Duration(in.Segundos)*time.Second, maxWait)
	}
	var respondidos []RespuestaOut
	if !finished(run.Status) {
		if e, err = s.Encargos.WaitEncargo(ctx, e.ID, k.ID, run.ID, k.Name); err != nil {
			return esperarOut{}, err
		}
		wctx, cancel := context.WithTimeout(ctx, wait)
		// A person answering one of the key's requests wakes the wait too.
		mira := s.mirarPedidos(wctx, k, cancel)
		got, werr := s.Plataforma.WaitRun(wctx, run.ID)
		cancel()
		respondidos = mira.respondidos()
		if got != nil {
			run = got
		}
		if werr != nil && !errors.Is(werr, context.DeadlineExceeded) && !(errors.Is(werr, context.Canceled) && ctx.Err() == nil) {
			return esperarOut{}, werr
		}
	}
	out := esperarOut{Terminada: finished(run.Status), Ejecucion: corrida(run, app.Name), PedidosRespondidos: respondidos}
	if !out.Terminada {
		out.Encargo = encargoOut(e, false)
		out.Nota = fmt.Sprintf("la ejecución %d sigue %s; vuelva a llamar encargo_esperar para seguir esperando", run.ID, run.Status)
		if len(respondidos) > 0 {
			out.Nota = fmt.Sprintf("una persona respondió su pedido %d (%s); ", respondidos[0].Pedido, respondidos[0].Dice) + out.Nota
		}
		err := s.comentariosNuevos(ctx, k, &out)
		return out, err
	}
	note := fmt.Sprintf("la ejecución %d terminó: %s", run.ID, run.Status)
	if e.Status == store.EncargoWaiting {
		resumed, err := s.Encargos.ResumeEncargo(context.WithoutCancel(ctx), e.ID, k.ID, k.Name, note)
		switch {
		case errors.Is(err, store.ErrEncargoState):
			// Another call of the same agent (one its client gave up on)
			// saw the run end first and already resumed the encargo.
			if resumed, err = s.Encargos.Encargo(ctx, e.ID); err != nil {
				return esperarOut{}, err
			}
		case err != nil:
			return esperarOut{}, err
		}
		e = resumed
	}
	out.Encargo, out.Nota = encargoOut(e, false), note
	err = s.comentariosNuevos(ctx, k, &out)
	return out, err
}

// comentariosNuevos adds to a wait's answer what people said about the
// encargo that no agent answered yet.
func (s *Server) comentariosNuevos(ctx context.Context, k store.AgentKey, out *esperarOut) error {
	hilo, err := s.hiloEncargo(context.WithoutCancel(ctx), k, out.Encargo.ID)
	out.ComentariosNuevos = nuevos(hilo)
	return err
}

// encargoEntregar (encargo_entregar) hands the agent's encargo over.
func (s *Server) encargoEntregar(ctx context.Context, k store.AgentKey, in entregarEncargoIn) (EncargoOut, error) {
	e, err := s.mine(ctx, k, in.ID)
	if err != nil {
		return EncargoOut{}, err
	}
	result := strings.TrimSpace(in.Resultado)
	if result == "" {
		return EncargoOut{}, errors.New("diga qué hizo y cómo lo comprobó")
	}
	if len(e.Avances(k.Name)) == 0 {
		return EncargoOut{}, errors.New("antes de entregar, deje al menos un avance con encargo_avance (qué hizo y cómo lo comprobó, en una o dos oraciones): así las personas ven cómo fue el trabajo. Si su sesión no tiene esa herramienta, empiece una nueva")
	}
	links := []string{}
	for _, l := range in.Enlaces {
		if l = strings.TrimSpace(l); l != "" {
			links = append(links, l)
		}
	}
	if len(links) > 10 {
		return EncargoOut{}, errors.New("hasta 10 enlaces")
	}
	if err := checkText(e.Title, result, nil); err != nil {
		return EncargoOut{}, err
	}
	if LooksSecret(strings.Join(links, " ")) {
		return EncargoOut{}, errSecret
	}
	aMano, err := frasesAMano(e, in.AMano)
	if err != nil {
		return EncargoOut{}, err
	}
	if s.AlEntregar != nil {
		// Its pull request opens now: the person sees it, its checks and its
		// preview copy before deciding.
		links = s.AlEntregar(ctx, e.OrgID, e.ID, e.Title, result, links)
	}
	if len(e.Acceptance) > 0 {
		if err := s.Encargos.FrasesAMano(ctx, e.ID, k.ID, aMano); err != nil {
			return EncargoOut{}, err
		}
	}
	d, err := s.Encargos.DeliverEncargo(ctx, e.ID, k.ID, k.Name, result, links)
	if err != nil {
		return EncargoOut{}, err
	}
	out := encargoOut(d, true)
	// Whether its branch goes in cleanly, and with which ready ones it
	// conflicts: asking works it out for the person's list too.
	out.Choques = s.choquesDe(ctx, k, d)
	return out, nil
}

// encargoAvance (encargo_avance) notes how the agent's encargo goes.
func (s *Server) encargoAvance(ctx context.Context, k store.AgentKey, in avanceIn) (EncargoOut, error) {
	e, err := s.mine(ctx, k, in.ID)
	if err != nil {
		return EncargoOut{}, err
	}
	texto, rama := strings.TrimSpace(in.Texto), strings.TrimSpace(in.Rama)
	switch {
	case texto == "":
		return EncargoOut{}, errors.New("diga qué hizo y qué sigue")
	case len([]rune(texto)) > store.AvanceMax:
		return EncargoOut{}, fmt.Errorf("un avance tiene hasta %d caracteres: lo demás va en la entrega", store.AvanceMax)
	case len(rama) > 200 || strings.ContainsAny(rama, " \t\n"):
		return EncargoOut{}, errors.New("la rama es un nombre de hasta 200 caracteres, sin espacios")
	case LooksSecret(texto + " " + rama):
		return EncargoOut{}, errSecret
	}
	a, err := s.Encargos.AvanceEncargo(ctx, e.ID, k.ID, k.Name, texto, rama)
	if errors.Is(err, store.ErrEncargoState) {
		return EncargoOut{}, stateErr(e, k, "solo se cuenta el avance de un encargo suyo, tomado")
	}
	if err != nil {
		return EncargoOut{}, err
	}
	return encargoOut(a, true), nil
}

// encargoSoltar (encargo_soltar) lets go of the agent's encargo, with why.
func (s *Server) encargoSoltar(ctx context.Context, k store.AgentKey, in soltarIn) (EncargoOut, error) {
	e, err := s.mine(ctx, k, in.ID)
	if err != nil {
		return EncargoOut{}, err
	}
	motivo := strings.TrimSpace(in.Motivo)
	if motivo == "" || LooksSecret(motivo) {
		return EncargoOut{}, errors.New("diga por qué lo suelta (sin secretos)")
	}
	r, err := s.Encargos.ReleaseEncargo(ctx, e.ID, k.ID, k.Name, motivo)
	if err != nil {
		return EncargoOut{}, err
	}
	return encargoOut(r, true), nil
}

// encargosDe summarizes encargos for ruta_inicio: pending ones the key may
// take, and the ones it has.
func (s *Server) encargosDe(ctx context.Context, k store.AgentKey) (pendientes, suyos []EncargoOut, err error) {
	list, err := s.Encargos.ListEncargos(ctx, k.OrgID, true, 50)
	if err != nil {
		return nil, nil, err
	}
	pendientes, suyos = []EncargoOut{}, []EncargoOut{}
	for _, e := range list {
		if !k.AllowsEncargo(e) {
			continue
		}
		switch {
		case e.Status == store.EncargoPending:
			pendientes = append(pendientes, encargoOut(e, false))
		case e.KeyID != nil && *e.KeyID == k.ID && (e.Status == store.EncargoTaken || e.Status == store.EncargoWaiting):
			suyos = append(suyos, encargoOut(e, false))
		}
	}
	return pendientes, suyos, nil
}
