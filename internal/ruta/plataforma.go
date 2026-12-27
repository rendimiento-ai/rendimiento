package ruta

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rendimiento-ai/rendimiento/internal/ancla"
	"github.com/rendimiento-ai/rendimiento/internal/choques"
	"github.com/rendimiento-ai/rendimiento/internal/externos"
	"github.com/rendimiento-ai/rendimiento/internal/libreta"
	"github.com/rendimiento-ai/rendimiento/internal/mesa"
	"github.com/rendimiento-ai/rendimiento/internal/paquetes"
	"github.com/rendimiento-ai/rendimiento/internal/revision"
	"github.com/rendimiento-ai/rendimiento/internal/store"
	"github.com/rendimiento-ai/rendimiento/internal/vueltas"
)

// Plataforma is what the platform's tools read and do: the apps, their runs,
// releases, logs, kept requests and problems, and running or cancelling CI.
// main wires it from the store and the platform.
type Plataforma interface {
	ListApps(ctx context.Context) ([]*store.App, error)
	GetApp(ctx context.Context, name string) (*store.App, error)
	GetAppByID(ctx context.Context, id int64) (*store.App, error)
	ListRuns(ctx context.Context, appID int64, limit int) ([]*store.Run, error)
	GetRun(ctx context.Context, id int64) (*store.Run, error)
	ListReleases(ctx context.Context, appID int64, limit int) ([]*store.Release, error)
	// ReleaseEvidence is what was seen of a release when it failed
	// verification (store.ErrNotFound: nothing was kept).
	ReleaseEvidence(ctx context.Context, appID, number int64) (*store.ReleaseEvidence, error)
	// StepLog is a step's whole log, from the database or the archive.
	StepLog(ctx context.Context, runID int64, step string) (string, error)
	ListTraces(ctx context.Context, q store.TraceQuery) ([]store.Trace, error)
	GetTrace(ctx context.Context, id string) (*store.Trace, []store.Span, error)
	ListProblems(ctx context.Context, app string, since time.Time, withDismissed bool, limit int) ([]store.Problem, error)
	// QueueRun puts a run of a branch in the CI queue.
	QueueRun(ctx context.Context, app *store.App, branch string) (*store.Run, error)
	CancelRun(ctx context.Context, id int64) error
	// RetryRun runs again what did not pass in a failed run.
	RetryRun(ctx context.Context, id int64) (*store.Run, error)
	// WaitRun returns a run once it has finished, or as it stands when ctx
	// ends (with ctx's error).
	WaitRun(ctx context.Context, id int64) (*store.Run, error)
	// Mesa is the app's work board: each branch, how it stands and who it
	// waits for.
	Mesa(ctx context.Context, app *store.App) (mesa.Board, error)
	// Libreta is the app's notebook: what was asked for it and whether it
	// is done.
	Libreta(ctx context.Context, app *store.App) (libreta.Libreta, error)
	// Choques is the map of the app's delivered encargos: which go into the
	// default branch cleanly, which conflict and where, and the order to
	// merge them (choques.Mapa). It waits a little for what is not known.
	Choques(ctx context.Context, app *store.App) (choques.Mapa, error)
}

// ---- inputs and outputs ----

type appIn struct {
	App string `json:"app" jsonschema:"el nombre de la aplicación"`
}

type ejecucionIn struct {
	ID int64 `json:"id" jsonschema:"el número de la ejecución"`
}

type registroIn struct {
	Ejecucion int64  `json:"ejecucion" jsonschema:"el número de la ejecución"`
	Paso      string `json:"paso" jsonschema:"el paso, p. ej. web:build o api:test"`
	Lineas    int    `json:"lineas,omitempty" jsonschema:"cuántas líneas del final, hasta 2000 (200 si se omite)"`
}

type solicitudesIn struct {
	Servicio string `json:"servicio,omitempty" jsonschema:"aplicación/servicio, p. ej. shop/web; vacío para todas"`
	Fallidas bool   `json:"fallidas,omitempty" jsonschema:"solo las que fallaron"`
}

type solicitudIn struct {
	ID string `json:"id" jsonschema:"el identificador de la traza"`
}

type lanzarIn struct {
	App  string `json:"app" jsonschema:"el nombre de la aplicación"`
	Rama string `json:"rama" jsonschema:"la rama a probar; no la principal, que despliega"`
}

// Revisor reads the security review of runs (encargo 167).
type Revisor interface {
	RevisionDe(ctx context.Context, runID int64) (*revision.Revision, error)
	RevisionReciente(ctx context.Context, appID int64, branch string) (*revision.Revision, int64, error)
}

// SeguridadOut is an app's newest security review, with its run.
type SeguridadOut struct {
	Ejecucion int64 `json:"ejecucion"`
	*revision.Revision
}

// Corrida is a run as agents see it.
type Corrida struct {
	ID        int64      `json:"id"`
	App       string     `json:"app"`
	Rama      string     `json:"rama"`
	Commit    string     `json:"commit"`
	Evento    string     `json:"evento"`
	Despliega bool       `json:"despliega"`
	Estado    string     `json:"estado"`
	Mensaje   string     `json:"mensaje,omitempty"`
	Creada    time.Time  `json:"creada"`
	Termino   *time.Time `json:"termino,omitempty"`
	Pasos     []Paso     `json:"pasos,omitempty"`
	// Fijadas: las versiones que la rama fija o baja en los manifiestos de
	// la app sin una retención que diga por qué (encargo 143). Antes de
	// integrarla, retenga cada una con su porqué (retencion_dejar) o quite
	// el pin.
	Fijadas []paquetes.Cambio `json:"fijadas,omitempty"`
	// Seguridad: la revisión de seguridad de su código (encargo 167): cada
	// hallazgo con su categoría OWASP, su gravedad, el porqué, la evidencia
	// y cómo arreglarlo. Si detenida es true, un secreto o un aviso crítico
	// sin pase la detuvo: arréglelo en su rama; dejarlo pasar es de una
	// persona.
	Seguridad *revision.Revision `json:"seguridad,omitempty"`
}

// Paso is one step of a run.
type Paso struct {
	ID      string `json:"id"`
	Tipo    string `json:"tipo"`
	Estado  string `json:"estado"`
	Mensaje string `json:"mensaje,omitempty"`
}

// Version is a release as agents see it.
type Version struct {
	Numero       int64     `json:"numero"`
	Commit       string    `json:"commit"`
	Reversion    bool      `json:"reversion,omitempty"`
	Verificacion string    `json:"verificacion,omitempty"`
	MensajeVerif string    `json:"mensaje_verificacion,omitempty"`
	Creada       time.Time `json:"creada"`
	// LoQueSeVio: of a release that failed verification, what its pods
	// showed then (their state, the warnings and their last lines).
	LoQueSeVio string `json:"lo_que_se_vio,omitempty"`
	// Politicas: what let it out (encargo 116), for an app with policies:
	// each merge it carries, the policy that decided it and who approved;
	// or that it came out another way (outside).
	Politicas []store.ReleasePolitica `json:"politicas,omitempty"`
}

// AppResumen is one app in apps_listar.
type AppResumen struct {
	Nombre          string   `json:"nombre"`
	Repo            string   `json:"repo"`
	RamaPrincipal   string   `json:"rama_principal"`
	UltimaEjecucion *Corrida `json:"ultima_ejecucion,omitempty"`
	Version         *Version `json:"version,omitempty"`
}

type appsOut struct {
	Apps []AppResumen `json:"apps"`
	// SoloLocal are the apps this key may not see because their data does
	// not leave and its model is outside (encargo 120).
	SoloLocal []string `json:"solo_local,omitempty" jsonschema:"aplicaciones que solo ven agentes con modelo local: esta llave es de un modelo externo"`
}

// Problema is a problem the platform recorded.
type Problema struct {
	Nivel      string    `json:"nivel"`
	Componente string    `json:"componente"`
	Mensaje    string    `json:"mensaje"`
	Detalle    string    `json:"detalle,omitempty"`
	Veces      int       `json:"veces"`
	Ultima     time.Time `json:"ultima"`
}

type estadoOut struct {
	App         AppResumen `json:"app"`
	Servicios   []string   `json:"servicios"`
	Ejecuciones []Corrida  `json:"ejecuciones"`
	Versiones   []Version  `json:"versiones"`
	Problemas   []Problema `json:"problemas"`
	// Libreta: lo que se pidió para la aplicación y si ya se hizo.
	Libreta *LibretaOut `json:"libreta,omitempty"`
	// Proteccion: cómo protege la forja la rama principal, en su última
	// revisión (encargo 141).
	Proteccion *ProteccionOut `json:"proteccion,omitempty"`
	// Retenciones: las actualizaciones de dependencias que la app decidió
	// esperar o no tomar, con su porqué (encargo 143). Léalas antes de
	// revertir o fijar una versión.
	Retenciones []RetencionOut `json:"retenciones,omitempty"`
	// Seguridad: la revisión de seguridad más reciente de la rama
	// principal (encargo 167) y su ejecución. Si detenida es true, el
	// despliegue no se hizo hasta que se arregle o una persona lo deje
	// pasar con su porqué.
	Seguridad *SeguridadOut `json:"seguridad,omitempty"`
	// GitOps: dónde guarda su configuración en git y cómo fue la última
	// escritura (encargo 157). Sin él, la aplicación no la guarda.
	GitOps *GitOpsOut `json:"gitops,omitempty"`
	// Ambientes: los ambientes antes de producción, en orden (encargo 158),
	// con la versión que corre en cada uno. Producción es Versiones. Sin
	// él, cada envío va directo a producción.
	Ambientes []AmbienteOut `json:"ambientes,omitempty"`
	// Integracion: los choques con la rama principal y las vueltas que dan
	// las ramas antes de integrarse (encargo 183), por semana.
	Integracion *vueltas.Medida `json:"integracion,omitempty"`
}

// Medidor is what of the platform measures an app's conflicts and the
// rounds its branches take before they are merged (encargo 183).
type Medidor interface {
	Vueltas(ctx context.Context, app *store.App) (vueltas.Medida, error)
}

// AmbienteOut is an environment before production, as agents see it.
type AmbienteOut struct {
	Nombre string `json:"nombre"`
	// Numero es la versión que corre ahí (0: ninguna todavía), del commit
	// Commit, desde Desde.
	Numero int64      `json:"numero,omitempty"`
	Commit string     `json:"commit,omitempty"`
	Desde  *time.Time `json:"desde,omitempty"`
	// Estado: pendiente, sana, fallida o reemplazada, con Mensaje.
	Estado  string `json:"estado,omitempty"`
	Mensaje string `json:"mensaje,omitempty"`
	// Siguiente es a dónde la lleva promover (produccion al final), y
	// Promovible dice que el siguiente aún no la tiene. Promover lo hace
	// una persona, desde la página de la aplicación.
	Siguiente  string `json:"siguiente"`
	Promovible bool   `json:"promovible"`
	// URL es la dirección del ambiente. Pasos son los de la versión más
	// nueva en camino (o la que corre): los de su ejecución, desplegar y
	// arrancar, cada uno hecho, en_curso, pendiente, fallo o saltado; Completo
	// cuando ya corre sana.
	URL      string    `json:"url,omitempty"`
	Pasos    []PasoOut `json:"pasos,omitempty"`
	Completo bool      `json:"completo"`
}

// PasoOut is a step of a version on its way to an environment.
type PasoOut struct {
	Paso    string `json:"paso"`
	Estado  string `json:"estado"`
	Detalle string `json:"detalle,omitempty"`
}

// Ambientador is what of the platform tells an app's environments before
// production (encargo 158).
type Ambientador interface {
	AmbientesDe(ctx context.Context, app *store.App) ([]AmbienteOut, error)
}

// GitOpsOut is where an app keeps its configuration in git, as agents see it.
type GitOpsOut struct {
	// Modo: espejo (rendimiento escribe cada versión que despliega; lo que
	// corre lo decide rendimiento, no el repositorio) o git (Git manda: lo
	// integrado en la rama del repositorio es lo que corre).
	Modo    string `json:"modo"`
	Repo    string `json:"repo"`
	Rama    string `json:"rama"`
	Carpeta string `json:"carpeta,omitempty"`
	// UltimaVersion es la última versión escrita, y UltimoCommit el último
	// commit que hizo.
	UltimaVersion *int64     `json:"ultima_version,omitempty"`
	UltimoCommit  string     `json:"ultimo_commit,omitempty"`
	Error         string     `json:"error,omitempty"`
	Cuando        *time.Time `json:"cuando,omitempty"`
	// Sincronia es, en modo git, cómo fue la última lectura del
	// repositorio, y Desvio lo que alguien cambió a mano en cada ambiente.
	Sincronia *SincroniaOut          `json:"sincronia,omitempty"`
	Desvio    map[string][]DesvioOut `json:"desvio,omitempty"`
}

// SincroniaOut is how the last read of a Git manda repository went.
type SincroniaOut struct {
	// Commit es el último commit leído y aplicado; Problemas, los archivos
	// que no se pudieron usar y los cambios que no se pudieron hacer (se
	// ignoran, no se aplican a medias).
	Commit    string     `json:"commit,omitempty"`
	Problemas string     `json:"problemas,omitempty"`
	Cuando    *time.Time `json:"cuando,omitempty"`
}

// DesvioOut is a field someone changed by hand, in Git manda mode: what git
// says and what runs. Regresar a lo de git, o guardarlo en git, lo decide
// una persona desde la página de la aplicación.
type DesvioOut struct {
	Objeto string `json:"objeto"`
	Campo  string `json:"campo"`
	Quien  string `json:"quien,omitempty"`
	Git    string `json:"git,omitempty"`
	Corre  string `json:"corre,omitempty"`
}

// Desviador gives the fields changed by hand in each of an app's
// environments (encargo 159).
type Desviador interface {
	DesviosDe(ctx context.Context, app *store.App) map[string][]DesvioOut
}

// ProteccionOut is how the forja protects an app's default branch, as
// agents see it.
type ProteccionOut struct {
	// Completa: no falta nada.
	Completa bool `json:"completa"`
	// Falta: lo que la regla de la forja no exige.
	Falta []string `json:"falta,omitempty"`
	// SinReglas: el plan de la forja no permite reglas en este repositorio
	// (GitHub gratis, repositorio privado): no hay nada que importar hasta
	// que sea público o cambie el plan.
	SinReglas bool `json:"sin_reglas,omitempty"`
	// Error: por qué no se pudo revisar la última vez.
	Error string `json:"error,omitempty"`
	// Revisada: cuándo se revisó.
	Revisada time.Time `json:"revisada"`
}

// proteccionOut is the agents' view of a look at the branch.
func proteccionOut(p *store.Proteccion) *ProteccionOut {
	out := &ProteccionOut{Completa: p.Completa(), SinReglas: p.SinReglas, Error: p.Error, Revisada: p.Revisada}
	for _, f := range []struct {
		ok  bool
		que string
	}{
		{p.Pull, "que los cambios entren solo por solicitud de cambios"},
		{p.Check, "que pase la revisión de rendimiento"},
		{p.NoForzar, "bloquear el push forzado"},
		{p.NoBorrar, "bloquear el borrado de la rama"},
	} {
		if !f.ok {
			out.Falta = append(out.Falta, f.que)
		}
	}
	return out
}

// LineaMesa is a line of the work board as agents see it.
type LineaMesa struct {
	// Grupo: usted (espera a una persona), trabajando, sobra (se puede
	// cerrar) u hoy (entró hoy).
	Grupo     string   `json:"grupo"`
	Motivo    string   `json:"motivo"`
	Rama      string   `json:"rama,omitempty"`
	Solicitud int      `json:"solicitud,omitempty"`
	Titulo    string   `json:"titulo,omitempty"`
	Ejecucion int64    `json:"ejecucion,omitempty"`
	Estado    string   `json:"estado,omitempty"`
	Fallaron  []string `json:"fallaron,omitempty"`
	Encargos  []int64  `json:"encargos,omitempty"`
	Agente    string   `json:"agente,omitempty"`
	CopiaDe   int      `json:"copia_de,omitempty"`
}

type mesaOut struct {
	App string `json:"app"`
	// GitHub es falso si no se pudo preguntar: faltan las solicitudes.
	GitHub bool        `json:"github"`
	Lineas []LineaMesa `json:"lineas"`
}

// gruposMesa are the board's groups in the agents' words.
var gruposMesa = map[string]string{mesa.GroupYou: "usted", mesa.GroupWorking: "trabajando", mesa.GroupSpare: "sobra", mesa.GroupToday: "hoy"}

type registroOut struct {
	Ejecucion int64  `json:"ejecucion"`
	Paso      string `json:"paso"`
	Lineas    int    `json:"lineas"`
	Cortado   bool   `json:"cortado"` // only the end is shown
	Registro  string `json:"registro"`
}

type solicitudesOut struct {
	Solicitudes []store.Trace `json:"solicitudes"`
}

type solicitudOut struct {
	Solicitud store.Trace  `json:"solicitud"`
	Tramos    []store.Span `json:"tramos"`
}

// ---- conversions ----

func corrida(r *store.Run, app string) Corrida {
	c := Corrida{ID: r.ID, App: app, Rama: r.Branch, Commit: short(r.SHA), Evento: r.Event, Despliega: r.Deploy, Estado: r.Status,
		Mensaje: r.Message, Creada: r.CreatedAt, Termino: r.FinishedAt}
	for _, s := range r.Steps {
		c.Pasos = append(c.Pasos, Paso{ID: s.ID, Tipo: s.Kind, Estado: s.Status, Mensaje: s.Message})
	}
	return c
}

// evidenciaLineas is how many of a failed container's last lines app_estado
// shows.
const evidenciaLineas = 30

func version(r *store.Release) Version {
	return Version{Numero: r.Number, Commit: short(r.SHA), Reversion: r.RollbackOf != nil, Verificacion: r.VerifyStatus,
		MensajeVerif: r.VerifyMessage, Creada: r.CreatedAt}
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// ---- the tools ----

// addPlataformaTools registers the platform's tools: reading for any key,
// running and cancelling CI for keys that write (with a cargo). A key
// limited to some apps sees and acts on those only.
func (s *Server) addPlataformaTools(srv herramientas, write bool) {
	addTool(s, srv, &mcp.Tool{Name: "apps_listar", Description: "Las aplicaciones que despliega la plataforma, con su última ejecución y su versión en producción."}, s.appsListar)
	addTool(s, srv, &mcp.Tool{Name: "informe_leer", Description: "Conteos de la Libreta por versión verificada o mes UTC. Las actualizaciones de dependencias forman parte del total de pedidos. Solicite títulos potencialmente privados solo para revisión."}, s.informeLeer)
	addTool(s, srv, &mcp.Tool{Name: "app_estado", Description: "El estado de una aplicación: sus servicios, sus últimas ejecuciones y versiones (con su verificación y, de una que no la superó, lo que se vio al fallar: el estado de sus pods, los avisos y sus últimas líneas), los problemas abiertos, su libreta (lo que se pidió para ella y si ya se hizo: lo abierto, y lo hecho o descartado esta semana), cómo protege la forja su rama principal (qué le falta a la regla), si guarda su configuración en git (GitOps: el repositorio y la última versión escrita; en modo Git manda, la última sincronía y lo que alguien cambió a mano), sus ambientes antes de producción con la versión que corre en cada uno, las dependencias que retiene, con su porqué, y sus choques con la rama principal y las vueltas de sus ramas antes de integrarse, por semana."}, s.appEstado)
	addTool(s, srv, &mcp.Tool{Name: "mesa_leer", Description: "La mesa de trabajo de una aplicación: cada rama con su solicitud de integración, su última ejecución y sus encargos, y a quién le toca (usted: una persona; trabajando; sobra: se puede cerrar; hoy: entró hoy). Léala antes de abrir una rama nueva: si ya hay una para lo mismo, siga en esa."}, s.mesaLeer)
	addTool(s, srv, &mcp.Tool{Name: "ejecucion_leer", Description: "Una ejecución de CI con sus pasos y el estado de cada uno, y las versiones que la rama fija sin una retención que diga por qué. Para ver por qué falló un paso, use paso_registro."}, s.ejecucionLeer)
	addTool(s, srv, &mcp.Tool{Name: "paso_registro", Description: "El final del registro de un paso de una ejecución (200 líneas si no se piden más)."}, s.pasoRegistro)
	addTool(s, srv, &mcp.Tool{Name: "solicitudes_listar", Description: "Las solicitudes que guardó el servicio de trazas (las que fallaron, las lentas y una muestra), de la más nueva a la más vieja; por servicio o solo las que fallaron."}, s.solicitudesListar)
	addTool(s, srv, &mcp.Tool{Name: "solicitud_leer", Description: "Una solicitud guardada con todos sus tramos (la cascada): servicio, nombre, duración, error, atributos y eventos de cada paso."}, s.solicitudLeer)
	if s.Bitacora != nil {
		addTool(s, srv, &mcp.Tool{Name: "bitacora_verificar", Description: "Revisa la bitácora de su organización: recorre la cadena de huellas (cada acción de personas y agentes lleva la del anterior) y la compara con la punta que la plataforma firmó fuera de la base de datos. Dice si está entera, o desde qué renglón se rompió y por qué."}, s.bitacoraVerificar)
	}
	if s.Externos != nil {
		addTool(s, srv, &mcp.Tool{Name: "externos_leer", Description: "Lo que sale de esta instalación: cada cosa con la que habla la plataforma (la forja, la IA, el correo, el DNS, las señales, el archivo...), a dónde va y si es local, externa, apagada o sin configurar, con la variable que la cambia; y la última prueba desde un pod de qué destinos respondieron de verdad. Solo la organización principal."}, s.externosLeer)
	}
	if write {
		addTool(s, srv, &mcp.Tool{Name: "ejecucion_lanzar", Description: "Pone en la cola de CI una ejecución de una rama, para probarla (pruebas y construcción). No se permite la rama principal, porque despliega a producción: eso lo hace una persona. Necesita un cargo abierto."}, s.ejecucionLanzar)
		addTool(s, srv, &mcp.Tool{Name: "ejecucion_cancelar", Description: "Cancela una ejecución en cola o en curso. Necesita un cargo abierto."}, s.ejecucionCancelar)
		s.addRetencionesTools(srv)
		s.addPedidosTools(srv)
		s.addSeguridadTools(srv)
		addTool(s, srv, &mcp.Tool{Name: "ejecucion_reintentar", Description: "Vuelve a correr lo que no pasó en una ejecución de una rama que falló (un tropiezo, no un error del código): lo que pasó se conserva. No en la rama principal, que despliega. Necesita un cargo abierto."}, s.ejecucionReintentar)
	}
}

// mesaLeer (mesa_leer) is an app's work board.
func (s *Server) mesaLeer(ctx context.Context, k store.AgentKey, in appIn) (mesaOut, error) {
	a, err := s.appFor(ctx, k, in.App)
	if err != nil {
		return mesaOut{}, err
	}
	if err := s.permitir(ctx, k, store.PermPlatformRead, a, "", "su mesa de trabajo"); err != nil {
		return mesaOut{}, err
	}
	b, err := s.Plataforma.Mesa(ctx, a)
	if err != nil {
		return mesaOut{}, err
	}
	out := mesaOut{App: a.Name, GitHub: b.GitHub, Lineas: []LineaMesa{}}
	for _, l := range b.Lines {
		ln := LineaMesa{Grupo: gruposMesa[l.Group], Motivo: l.Why, Rama: l.Branch, Solicitud: l.Pull, Titulo: l.PullTitle,
			Ejecucion: l.Run, Estado: l.RunStatus, Fallaron: l.Failed, Agente: l.Agent, CopiaDe: l.CopyOf}
		for _, e := range l.Encargos {
			ln.Encargos = append(ln.Encargos, e.ID)
		}
		out.Lineas = append(out.Lineas, ln)
	}
	return out, nil
}

// appFor finds an app the key may use.
func (s *Server) appFor(ctx context.Context, k store.AgentKey, name string) (*store.App, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("falta el nombre de la aplicación")
	}
	if k.Oculta(name) {
		return nil, errSoloLocal(name)
	}
	if !k.AllowsApp(name) {
		return nil, fmt.Errorf("esta llave no tiene acceso a la aplicación %s", name)
	}
	a, err := s.Plataforma.GetApp(ctx, name)
	if err == nil && a.OrgID != k.OrgID {
		err = store.ErrNotFound // another organization's app does not exist here
	}
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("no existe la aplicación %s", name)
	}
	return a, err
}

// errSoloLocal is what an external key is told of an app whose data does
// not leave (encargo 120).
func errSoloLocal(app string) error {
	return fmt.Errorf("%s solo la ven agentes con modelo local: los datos de esta aplicación no salen, y esta llave es de un modelo externo. Si su modelo corre en esta instalación, pida que marquen su llave como «modelo interno» (Ruta → Cuaderno → Llaves de acceso)", app)
}

// runFor finds a run of an app the key may use.
func (s *Server) runFor(ctx context.Context, k store.AgentKey, id int64) (*store.Run, *store.App, error) {
	r, err := s.Plataforma.GetRun(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil, fmt.Errorf("no existe la ejecución %d", id)
	}
	if err != nil {
		return nil, nil, err
	}
	a, err := s.Plataforma.GetAppByID(ctx, r.AppID)
	if err != nil {
		return nil, nil, err
	}
	if a.OrgID != k.OrgID {
		return nil, nil, fmt.Errorf("no existe la ejecución %d", id)
	}
	if k.Oculta(a.Name) {
		return nil, nil, errSoloLocal(a.Name)
	}
	if !k.AllowsApp(a.Name) {
		return nil, nil, fmt.Errorf("esta llave no tiene acceso a la aplicación de la ejecución %d", id)
	}
	return r, a, nil
}

func (s *Server) resumen(ctx context.Context, a *store.App) (AppResumen, error) {
	out := AppResumen{Nombre: a.Name, Repo: a.Repo, RamaPrincipal: a.DefaultBranch}
	runs, err := s.Plataforma.ListRuns(ctx, a.ID, 1)
	if err != nil {
		return out, err
	}
	if len(runs) > 0 {
		c := corrida(runs[0], a.Name)
		out.UltimaEjecucion = &c
	}
	rels, err := s.Plataforma.ListReleases(ctx, a.ID, 1)
	if err != nil {
		return out, err
	}
	if len(rels) > 0 {
		v := version(rels[0])
		out.Version = &v
	}
	return out, nil
}

// appsListar (apps_listar) lists the apps the key may see.
func (s *Server) appsListar(ctx context.Context, k store.AgentKey, _ empty) (appsOut, error) {
	apps, err := s.Plataforma.ListApps(ctx)
	if err != nil {
		return appsOut{}, err
	}
	out := appsOut{Apps: []AppResumen{}}
	for _, a := range apps {
		if a.OrgID == k.OrgID && k.Oculta(a.Name) {
			out.SoloLocal = append(out.SoloLocal, a.Name)
			continue
		}
		if a.OrgID != k.OrgID || !k.AllowsApp(a.Name) {
			continue
		}
		r, err := s.resumen(ctx, a)
		if err != nil {
			return out, err
		}
		out.Apps = append(out.Apps, r)
	}
	return out, nil
}

// appEstado (app_estado) is one app: services, recent runs and releases,
// and its open problems.
func (s *Server) appEstado(ctx context.Context, k store.AgentKey, in appIn) (estadoOut, error) {
	a, err := s.appFor(ctx, k, in.App)
	if err != nil {
		return estadoOut{}, err
	}
	if err := s.permitir(ctx, k, store.PermPlatformRead, a, "", "su estado"); err != nil {
		return estadoOut{}, err
	}
	r, err := s.resumen(ctx, a)
	if err != nil {
		return estadoOut{}, err
	}
	out := estadoOut{App: r, Servicios: []string{}, Ejecuciones: []Corrida{}, Versiones: []Version{}, Problemas: []Problema{}}
	for _, svc := range a.Spec.Services {
		out.Servicios = append(out.Servicios, svc.Name)
	}
	runs, err := s.Plataforma.ListRuns(ctx, a.ID, 10)
	if err != nil {
		return out, err
	}
	for _, run := range runs {
		out.Ejecuciones = append(out.Ejecuciones, corrida(run, a.Name))
	}
	rels, err := s.Plataforma.ListReleases(ctx, a.ID, 5)
	if err != nil {
		return out, err
	}
	for _, rel := range rels {
		v := version(rel)
		if rel.VerifyStatus == store.VerifyFailed || rel.VerifyStatus == store.VerifyFailedKept {
			if ev, err := s.Plataforma.ReleaseEvidence(ctx, a.ID, rel.Number); err == nil {
				v.LoQueSeVio = ev.Summary(evidenciaLineas)
			}
		}
		if pol, ok := s.Plataforma.(interface {
			ReleasePoliticas(ctx context.Context, releaseID int64) ([]store.ReleasePolitica, error)
		}); ok {
			v.Politicas, _ = pol.ReleasePoliticas(ctx, rel.ID)
		}
		out.Versiones = append(out.Versiones, v)
	}
	probs, err := s.Plataforma.ListProblems(ctx, a.Name, time.Now().AddDate(0, 0, -7), false, 10)
	if err != nil {
		return out, err
	}
	for _, p := range probs {
		if p.ResolvedAt == nil {
			out.Problemas = append(out.Problemas, Problema{Nivel: p.Level, Componente: p.Component, Mensaje: p.Message, Detalle: p.Detail, Veces: p.Count, Ultima: p.LastAt})
		}
	}
	// The libreta is a help, not the answer: without it the rest still is.
	if l, err := s.Plataforma.Libreta(ctx, a); err == nil {
		out.Libreta = libretaOut(l, time.Now())
		if m, err := s.Plataforma.Choques(ctx, a); err == nil {
			out.Libreta.conChoques(m)
		} else {
			s.Log.Warn("app_estado: conflicts", "app", a.Name, "err", err)
		}
	} else {
		s.Log.Warn("app_estado: libreta", "app", a.Name, "err", err)
	}
	if pr, ok := s.Plataforma.(interface {
		Proteccion(ctx context.Context, appID int64) (*store.Proteccion, error)
	}); ok {
		if p, err := pr.Proteccion(ctx, a.ID); err == nil {
			out.Proteccion = proteccionOut(p)
		}
	}
	if gp, ok := s.Plataforma.(interface {
		AppGitOps(ctx context.Context, appID int64) (*store.AppGitOps, error)
	}); ok {
		if g, err := gp.AppGitOps(ctx, a.ID); err == nil && g.Mode != store.GitOpsApagado {
			out.GitOps = &GitOpsOut{Modo: g.Mode, Repo: g.Repo, Rama: g.Branch, Carpeta: g.Folder,
				UltimaVersion: g.LastRelease, UltimoCommit: g.LastCommit, Error: g.LastError, Cuando: g.LastAt}
			if g.Mode == store.GitOpsGit {
				out.GitOps.Sincronia = &SincroniaOut{Commit: g.SyncCommit, Problemas: g.SyncError, Cuando: g.SyncAt}
				if d, ok := s.Plataforma.(Desviador); ok {
					if m := d.DesviosDe(ctx, a); len(m) > 0 {
						out.GitOps.Desvio = m
					}
				}
			}
		}
	}
	out.Retenciones = s.retencionesDe(ctx, a)
	if rv, ok := s.Plataforma.(Revisor); ok {
		if rev, run, err := rv.RevisionReciente(ctx, a.ID, a.DefaultBranch); err == nil {
			out.Seguridad = &SeguridadOut{Ejecucion: run, Revision: rev}
		}
	}
	if am, ok := s.Plataforma.(Ambientador); ok && len(a.Spec.Before()) > 0 {
		if envs, err := am.AmbientesDe(ctx, a); err == nil {
			out.Ambientes = envs
		} else {
			s.Log.Warn("app_estado: environments", "app", a.Name, "err", err)
		}
	}
	if me, ok := s.Plataforma.(Medidor); ok {
		if v, err := me.Vueltas(ctx, a); err == nil {
			v = v.Corta()
			out.Integracion = &v
		} else {
			s.Log.Warn("app_estado: conflicts and rounds", "app", a.Name, "err", err)
		}
	}
	return out, nil
}

// ejecucionLeer (ejecucion_leer) is one run with its steps.
func (s *Server) ejecucionLeer(ctx context.Context, k store.AgentKey, in ejecucionIn) (Corrida, error) {
	r, a, err := s.runFor(ctx, k, in.ID)
	if err != nil {
		return Corrida{}, err
	}
	if err := s.permitir(ctx, k, store.PermPlatformRead, a, "", fmt.Sprintf("la ejecución %d", in.ID)); err != nil {
		return Corrida{}, err
	}
	c := corrida(r, a.Name)
	if f, ok := s.Plataforma.(interface {
		FijadasDe(ctx context.Context, runID int64) ([]paquetes.Cambio, error)
	}); ok {
		if fijadas, err := f.FijadasDe(ctx, r.ID); err == nil && len(fijadas) > 0 {
			c.Fijadas = fijadas
		}
	}
	if rv, ok := s.Plataforma.(Revisor); ok {
		if rev, err := rv.RevisionDe(ctx, r.ID); err == nil {
			c.Seguridad = rev
		}
	}
	return c, nil
}

// pasoRegistro (paso_registro) is the end of a step's log.
func (s *Server) pasoRegistro(ctx context.Context, k store.AgentKey, in registroIn) (registroOut, error) {
	_, a, err := s.runFor(ctx, k, in.Ejecucion)
	if err != nil {
		return registroOut{}, err
	}
	if err := s.permitir(ctx, k, store.PermPlatformRead, a, "", fmt.Sprintf("el registro del paso %s de la ejecución %d", in.Paso, in.Ejecucion)); err != nil {
		return registroOut{}, err
	}
	n := in.Lineas
	if n <= 0 {
		n = 200
	}
	n = min(n, 2000)
	log, err := s.Plataforma.StepLog(ctx, in.Ejecucion, in.Paso)
	if errors.Is(err, store.ErrNotFound) {
		return registroOut{}, fmt.Errorf("la ejecución %d no tiene el paso %q", in.Ejecucion, in.Paso)
	}
	if err != nil {
		return registroOut{}, err
	}
	lines := strings.Split(strings.TrimRight(log, "\n"), "\n")
	out := registroOut{Ejecucion: in.Ejecucion, Paso: in.Paso}
	if len(lines) > n {
		lines, out.Cortado = lines[len(lines)-n:], true
	}
	out.Lineas, out.Registro = len(lines), strings.Join(lines, "\n")
	if LooksSecret(out.Registro) {
		out.Registro = "(el registro parece contener un secreto; ábralo en la interfaz)"
	}
	return out, nil
}

// visibleApps are the apps a key may see: its organization's, narrowed to
// the key's apps if it has a list.
func (s *Server) visibleApps(ctx context.Context, k store.AgentKey) (map[string]bool, error) {
	apps, err := s.Plataforma.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, a := range apps {
		if a.OrgID == k.OrgID && k.AllowsApp(a.Name) {
			out[a.Name] = true
		}
	}
	return out, nil
}

// firstOf is a list's first, or "".
func firstOf(l []string) string {
	if len(l) == 0 {
		return ""
	}
	return l[0]
}

// traceAllowed says whether a request went through one of the visible apps
// (services are app/service).
func traceAllowed(visible map[string]bool, services []string) bool {
	for _, svc := range services {
		if app, _, _ := strings.Cut(svc, "/"); visible[app] {
			return true
		}
	}
	return false
}

// solicitudesListar (solicitudes_listar) lists kept requests.
func (s *Server) solicitudesListar(ctx context.Context, k store.AgentKey, in solicitudesIn) (solicitudesOut, error) {
	visible, err := s.visibleApps(ctx, k)
	if err != nil {
		return solicitudesOut{}, err
	}
	if in.Servicio != "" {
		app, _, _ := strings.Cut(in.Servicio, "/")
		if !visible[app] {
			return solicitudesOut{}, fmt.Errorf("esta llave no tiene acceso a la aplicación %s", app)
		}
		a, err := s.appFor(ctx, k, app)
		if err != nil {
			return solicitudesOut{}, err
		}
		if err := s.permitir(ctx, k, store.PermPlatformRead, a, "", "sus solicitudes guardadas"); err != nil {
			return solicitudesOut{}, err
		}
	}
	for app := range visible {
		if s.modoPara(ctx, k, store.PermPlatformRead, app) != store.ModoAlways {
			delete(visible, app) // off, or it would ask: left out of a list
		}
	}
	list, err := s.Plataforma.ListTraces(ctx, store.TraceQuery{Service: in.Servicio, ErrorsOnly: in.Fallidas, Limit: 30})
	if err != nil {
		return solicitudesOut{}, err
	}
	out := solicitudesOut{Solicitudes: []store.Trace{}}
	for _, t := range list {
		if traceAllowed(visible, t.Services) {
			out.Solicitudes = append(out.Solicitudes, t)
		}
	}
	return out, nil
}

// solicitudLeer (solicitud_leer) is one kept request with its spans.
func (s *Server) solicitudLeer(ctx context.Context, k store.AgentKey, in solicitudIn) (solicitudOut, error) {
	t, spans, err := s.Plataforma.GetTrace(ctx, strings.TrimSpace(in.ID))
	if errors.Is(err, store.ErrNotFound) {
		return solicitudOut{}, fmt.Errorf("no se guardó la solicitud %s, o ya venció su día", in.ID)
	}
	if err != nil {
		return solicitudOut{}, err
	}
	visible, err := s.visibleApps(ctx, k)
	if err != nil {
		return solicitudOut{}, err
	}
	if !traceAllowed(visible, t.Services) {
		return solicitudOut{}, errors.New("esta llave no tiene acceso a las aplicaciones de esa solicitud")
	}
	if first, _, _ := strings.Cut(firstOf(t.Services), "/"); first != "" {
		if a, err := s.appFor(ctx, k, first); err == nil {
			if err := s.permitir(ctx, k, store.PermPlatformRead, a, "", "la solicitud "+t.ID); err != nil {
				return solicitudOut{}, err
			}
		}
	}
	return solicitudOut{Solicitud: *t, Tramos: spans}, nil
}

// ejecucionLanzar (ejecucion_lanzar) queues a run of a branch other than
// the default one: agents test; deploying stays with people.
func (s *Server) ejecucionLanzar(ctx context.Context, k store.AgentKey, in lanzarIn) (Corrida, error) {
	c, err := s.cargoFor(ctx, k)
	if err != nil {
		return Corrida{}, err
	}
	a, err := s.appFor(ctx, k, in.App)
	if err != nil {
		return Corrida{}, err
	}
	branch := strings.TrimSpace(in.Rama)
	switch {
	case branch == "":
		return Corrida{}, errors.New("falta la rama")
	case strings.EqualFold(branch, a.DefaultBranch):
		return Corrida{}, fmt.Errorf("%s es la rama principal de %s: ejecutarla despliega a producción, y eso lo hace una persona", branch, a.Name)
	}
	if err := s.permitirEn(ctx, k, store.PermEffects, a, "rerun:"+branch, branch, "correr la rama "+branch); err != nil {
		return Corrida{}, err
	}
	r, err := s.Plataforma.QueueRun(ctx, a, branch)
	if err != nil {
		return Corrida{}, err
	}
	if r == nil {
		return Corrida{}, fmt.Errorf("no se puso en cola: la rama %s no tiene un rendimiento.yaml válido", branch)
	}
	// The branch answers what the agent wrote or changed about the app in
	// this cargo: its libreta shows it on that branch.
	if _, err := s.Store.LinkCargoEntries(ctx, c.ID, k.OrgID, a.Name, branch, k.Name); err != nil {
		s.Log.Warn("libreta: link the cargo's entries", "app", a.Name, "branch", branch, "err", err)
	}
	return corrida(r, a.Name), nil
}

// ejecucionReintentar (ejecucion_reintentar) runs again what did not pass
// in a failed run of a branch; a run of the main branch deploys, and that
// is a person's.
func (s *Server) ejecucionReintentar(ctx context.Context, k store.AgentKey, in ejecucionIn) (Corrida, error) {
	if _, err := s.cargoFor(ctx, k); err != nil {
		return Corrida{}, err
	}
	r, a, err := s.runFor(ctx, k, in.ID)
	if err != nil {
		return Corrida{}, err
	}
	if r.Deploy {
		return Corrida{}, fmt.Errorf("la ejecución %d es de la rama principal de %s: reintentarla despliega, y eso lo hace una persona", in.ID, a.Name)
	}
	if err := s.permitirEn(ctx, k, store.PermEffects, a, fmt.Sprintf("retry:%d", in.ID), r.Branch, fmt.Sprintf("reintentar la ejecución %d de la rama %s", in.ID, r.Branch)); err != nil {
		return Corrida{}, err
	}
	if r, err = s.Plataforma.RetryRun(ctx, in.ID); err != nil {
		return Corrida{}, err
	}
	return corrida(r, a.Name), nil
}

// ejecucionCancelar (ejecucion_cancelar) cancels a queued or running run.
func (s *Server) ejecucionCancelar(ctx context.Context, k store.AgentKey, in ejecucionIn) (Corrida, error) {
	if _, err := s.cargoFor(ctx, k); err != nil {
		return Corrida{}, err
	}
	_, a, err := s.runFor(ctx, k, in.ID)
	if err != nil {
		return Corrida{}, err
	}
	if err := s.Plataforma.CancelRun(ctx, in.ID); err != nil {
		return Corrida{}, err
	}
	r, err := s.Plataforma.GetRun(ctx, in.ID)
	if err != nil {
		return Corrida{}, err
	}
	return corrida(r, a.Name), nil
}

// bitacoraVerificar (bitacora_verificar) checks the key's organization's
// bitácora: the chain, and against its signed tip (encargo 119).
func (s *Server) bitacoraVerificar(ctx context.Context, k store.AgentKey, _ empty) (ancla.Estado, error) {
	return s.Bitacora(ctx, k.OrgID)
}

// externosLeer (externos_leer) is «What leaves here» (encargo 110): the
// platform's own, so only keys of the main organization read it.
func (s *Server) externosLeer(ctx context.Context, k store.AgentKey, _ empty) (externos.Vista, error) {
	if k.OrgID != store.DefaultOrg {
		return externos.Vista{}, errors.New("lo que sale de la plataforma solo lo ve la organización principal")
	}
	return s.Externos(ctx), nil
}
