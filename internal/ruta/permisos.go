package ruta

// Each MCP key's permissions (Ruta 184), as the coding agent's: the Ruta
// and the list of apps (code_read) always; the platform's reading tools
// need platform_read; infra_leer infra_read; copias_leer copies_read; and
// running a branch, retrying a run, restarting a service and remaking a
// copy need effects, which a person allows one use at a time. Off, the
// tool answers that it is off; ask, the call asks a person (it shows in
// «Para usted») and answers so, and once given, the next call works.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rendimiento-ai/rendimiento/internal/destino"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Permisos is where the keys' permissions are kept (store.Store); nil:
// no permissions are checked, as before they existed (tests of other
// tools).
type Permisos interface {
	PermisoDecide(ctx context.Context, orgID int64, sujeto, permiso, app, accion string, encargoID int64) (store.Decision, error)
	UsarPermisoDado(ctx context.Context, id int64) (bool, error)
	PedirPermiso(ctx context.Context, p store.PermisoPedido) (store.PermisoPedido, error)
	PermisoPedidoDe(ctx context.Context, id int64) (store.PermisoPedido, error)
	PedidosAbiertos(ctx context.Context, orgID int64, sujeto string) ([]store.PermisoPedido, error)
}

// Infra is what infra_leer, copias_leer and the effects tools use
// (platform.AgentInfra); nil: they are not offered.
type Infra interface {
	MirarApp(ctx context.Context, app *store.App, q destino.Mirar) (destino.Mirada, error)
	ReiniciarServicio(ctx context.Context, app *store.App, servicio string) error
	RehacerCopia(ctx context.Context, app *store.App, number int, who string) (string, error)
	CopiasTexto(ctx context.Context, app *store.App) (string, error)
	// CorreTexto is what runs where the app deploys and git does not
	// describe, and what asks for attention (encargo 162).
	CorreTexto(ctx context.Context, app *store.App) (string, error)
}

// nombrePermiso is a permission in the agents' words.
var nombrePermiso = map[string]string{
	store.PermPlatformRead: "ver ejecuciones, registros de pasos y solicitudes",
	store.PermInfraRead:    "ver la infraestructura de su app",
	store.PermSandbox:      "correr comandos en la caja de arena",
	store.PermCopiesRead:   "ver sus copias de vista previa",
	store.PermEffects:      "una acción con efecto",
}

// ErrPermisoApagado is a tool whose permission is off for the key.
var ErrPermisoApagado = errors.New("permiso apagado")

// decidirCon is a question to the permissions with its branch, when the
// store answers whole questions (store.Store, encargo 125); else as before.
func decidirCon(ctx context.Context, p Permisos, c store.PermisoConsulta) (store.Decision, error) {
	if pc, ok := p.(interface {
		PermisoDecideCon(context.Context, store.PermisoConsulta) (store.Decision, error)
	}); ok {
		return pc.PermisoDecideCon(ctx, c)
	}
	return p.PermisoDecide(ctx, c.OrgID, c.Sujeto, c.Permiso, c.App, c.Accion, c.EncargoID)
}

// modoPara is the key's mode for a permission on an app, without asking:
// for lists that leave out what it may not see.
func (s *Server) modoPara(ctx context.Context, k store.AgentKey, permiso, app string) string {
	sujeto := store.SujetoLlave(k.ID)
	if s.Permisos == nil {
		return store.ModoAlways
	}
	d, err := decidirCon(ctx, s.Permisos, store.PermisoConsulta{OrgID: k.OrgID, Sujeto: sujeto, Permiso: permiso, App: app})
	if err != nil {
		return store.ModoOff
	}
	if d.Puede() {
		return store.ModoAlways
	}
	return d.Modo
}

// porRegla is which rule decided, for an answer that says no or asks.
func porRegla(d store.Decision) string {
	if d.Regla == nil {
		return ""
	}
	return " Lo decidió " + d.Regla.Es() + "."
}

// permitir says whether the key may use a permission on an app now: nil,
// or why not. In mode ask with nothing given, it asks a person (once:
// another call joins the same request) and says so; que is what the call
// reads or does, accion the exact action for effects.
func (s *Server) permitir(ctx context.Context, k store.AgentKey, permiso string, a *store.App, accion, que string) error {
	return s.permitirEn(ctx, k, permiso, a, accion, "", que)
}

// permitirEn is permitir for an action about a branch (a run to retry, a
// branch to run): the rules about branches and the key's own encargo's
// branch read it. Every answer that says no or asks says which rule
// decided (encargo 125).
func (s *Server) permitirEn(ctx context.Context, k store.AgentKey, permiso string, a *store.App, accion, rama, que string) error {
	if permiso == store.PermCodeRead {
		return nil
	}
	sujeto := store.SujetoLlave(k.ID)
	if s.Permisos == nil {
		return nil
	}
	d, err := decidirCon(ctx, s.Permisos, store.PermisoConsulta{OrgID: k.OrgID, Sujeto: sujeto, Permiso: permiso, App: a.Name, Accion: accion, Rama: rama})
	if err != nil {
		return err
	}
	switch {
	case d.Modo == store.ModoOff && d.Fuera:
		return fmt.Errorf("%w: «%s» de esta llave es solo para %s, no para %s (IA → Permisos).%s", ErrPermisoApagado, nombrePermiso[permiso], strings.Join(d.Apps, ", "), a.Name, porRegla(d))
	case d.Modo == store.ModoOff && d.Regla != nil && !d.Regla.Omision:
		return fmt.Errorf("%w: %s no deja a esta llave %s en %s.%s Siga sin eso y dígalo en su entrega", ErrPermisoApagado, d.Regla.Es(), que, a.Name, "")
	case d.Modo == store.ModoOff:
		return fmt.Errorf("%w: «%s» está apagado para esta llave (IA → Permisos). Siga sin eso y dígalo en su entrega", ErrPermisoApagado, nombrePermiso[permiso])
	case d.Modo == store.ModoAlways:
		return nil
	case d.Dado != nil:
		if d.Dado.Alcance != store.AlcanceOnce {
			return nil
		}
		if ok, err := s.Permisos.UsarPermisoDado(ctx, d.Dado.ID); err != nil || ok {
			return err
		}
	}
	p := store.PermisoPedido{OrgID: k.OrgID, Sujeto: sujeto, Permiso: permiso, App: a.Name, Accion: accion, Que: que, AskedBy: k.Name, Personas: d.Personas}
	if d.Regla != nil && !d.Regla.Omision {
		p.Regla = d.Regla.Nombre
	}
	if c, err := s.Store.OpenCargo(ctx, k.ID); err == nil {
		p.CargoID = &c.ID
	}
	p, err = s.Permisos.PedirPermiso(context.WithoutCancel(ctx), p)
	if err != nil {
		return err
	}
	quien := k.CreatedBy
	if quien == "" || quien == "rendimiento" {
		quien = "una persona de su organización"
	}
	if d.Personas >= 2 {
		quien = "dos personas distintas (" + quien + " y otra más)"
	}
	return fmt.Errorf("necesita permiso: «%s» para %s (%s).%s Se le pidió a %s en «Para usted» (pedido %d). Diga por qué con permiso_pedir (pedido %d y por_que): así decide mejor. Luego espere la respuesta con permiso_esperar (pedido %d), que vuelve en cuanto la persona responde, o siga con lo demás (encargo_esperar también le avisa); cuando le dé permiso, vuelva a llamar esta herramienta",
		nombrePermiso[permiso], a.Name, que, porRegla(d), quien, p.ID, p.ID, p.ID)
}

// toolPermiso is the permission each MCP tool beyond code_read needs, for
// the bitácora.
var toolPermiso = map[string]string{
	"informe_leer": store.PermPlatformRead,
	"app_estado":   store.PermPlatformRead, "mesa_leer": store.PermPlatformRead, "ejecucion_leer": store.PermPlatformRead,
	"paso_registro": store.PermPlatformRead, "externos_leer": store.PermPlatformRead, "solicitudes_listar": store.PermPlatformRead, "solicitud_leer": store.PermPlatformRead,
	"infra_leer": store.PermInfraRead, "corre_leer": store.PermInfraRead, "copias_leer": store.PermCopiesRead,
	"ejecucion_lanzar": store.PermEffects, "ejecucion_reintentar": store.PermEffects, "servicio_reiniciar": store.PermEffects, "copia_rehacer": store.PermEffects,
	"retencion_dejar": store.PermEffects, "retencion_levantar": store.PermEffects, "paso_pedir": store.PermEffects,
	"seguridad_sugerir": store.PermPlatformRead,
}

// ---- inputs and outputs ----

type permisoPedirIn struct {
	Pedido  int64  `json:"pedido,omitempty" jsonschema:"el número del pedido que dio la herramienta; vacío para uno nuevo"`
	Permiso string `json:"permiso,omitempty" jsonschema:"para uno nuevo: platform_read, infra_read, copies_read o effects"`
	App     string `json:"app,omitempty" jsonschema:"para uno nuevo: la aplicación"`
	Que     string `json:"que,omitempty" jsonschema:"qué quiere ver o hacer, corto"`
	PorQue  string `json:"por_que" jsonschema:"por qué: la persona lo lee para decidir"`
	Ventana string `json:"ventana,omitempty" jsonschema:"de cuándo a cuándo, si es de un rato (p. ej. de las 05:44 a las 05:54)"`
}

type pedidoOut struct {
	Pedido  int64  `json:"pedido"`
	Permiso string `json:"permiso"`
	App     string `json:"app"`
	Estado  string `json:"estado"`
}

type permisoEsperarIn struct {
	Pedido   int64 `json:"pedido" jsonschema:"el número del pedido"`
	Segundos int   `json:"segundos,omitempty" jsonschema:"cuánto esperar como máximo en esta llamada, hasta 50 (50 si se omite)"`
}

// RespuestaOut is a request and, once a person answered, their answer.
type RespuestaOut struct {
	Pedido     int64  `json:"pedido"`
	Permiso    string `json:"permiso"`
	App        string `json:"app"`
	Que        string `json:"que"`
	Respondido bool   `json:"respondido"`
	// Respuesta is once, encargo, cargo, always or no; Dice says it in words.
	Respuesta string `json:"respuesta,omitempty"`
	Dice      string `json:"dice,omitempty"`
	Quien     string `json:"quien,omitempty"`
	Nota      string `json:"nota"`
}

// respuestaDe is a request as an agent reads it, with what to do next.
func respuestaDe(p store.PermisoPedido) RespuestaOut {
	out := RespuestaOut{Pedido: p.ID, Permiso: p.Permiso, App: p.App, Que: p.Que, Respondido: p.AnsweredAt != nil}
	if !out.Respondido {
		out.Nota = fmt.Sprintf("nadie ha respondido el pedido %d; vuelva a llamar permiso_esperar para seguir esperando, o siga con lo demás", p.ID)
		return out
	}
	out.Respuesta, out.Quien = p.Answer, p.AnsweredBy
	switch p.Answer {
	case store.PedidoNo:
		out.Dice = "no"
		out.Nota = "la persona dijo que no: siga sin eso y dígalo en su entrega"
		return out
	case store.AlcanceOnce:
		out.Dice = "sí, solo esta vez"
	case store.AlcanceEncargo:
		out.Dice = "sí, mientras dure su encargo"
	case store.AlcanceCargo:
		out.Dice = "sí, mientras dure su cargo"
	case store.AlcanceAlways:
		out.Dice = "sí, siempre para " + p.App
	default:
		out.Dice = p.Answer
	}
	out.Nota = "ya tiene permiso: vuelva a llamar la herramienta que lo pidió (" + p.Que + ")"
	return out
}

type infraIn struct {
	App      string   `json:"app" jsonschema:"el nombre de la aplicación"`
	Que      []string `json:"que,omitempty" jsonschema:"pods, events, logs o rollout; vacío para pods, eventos y rollout"`
	Servicio string   `json:"servicio,omitempty" jsonschema:"solo este servicio de la aplicación"`
	Lineas   int      `json:"lineas,omitempty" jsonschema:"de los registros: cuántas líneas del final, hasta 500 (100 si se omite)"`
	Anterior bool     `json:"anterior,omitempty" jsonschema:"de los registros: los del contenedor anterior, el que terminó"`
	Minutos  int      `json:"minutos,omitempty" jsonschema:"cuánto hacia atrás, en minutos, hasta 1440 (60 si se omite)"`
}

type infraOut struct {
	App   string `json:"app"`
	Donde string `json:"donde"`
	Texto string `json:"texto"`
}

type copiasOut struct {
	App   string `json:"app"`
	Texto string `json:"texto"`
}

type reiniciarIn struct {
	App      string `json:"app" jsonschema:"el nombre de la aplicación"`
	Servicio string `json:"servicio" jsonschema:"el servicio a reiniciar"`
}

type rehacerIn struct {
	App       string `json:"app" jsonschema:"el nombre de la aplicación"`
	Solicitud int    `json:"solicitud" jsonschema:"el número de la solicitud de cambios de la copia"`
}

type hechoOut struct {
	App   string `json:"app"`
	Hecho string `json:"hecho"`
}

// ---- the tools ----

// addPermisoTools registers permiso_pedir, and the infrastructure, copies
// and effects tools when the platform gives them.
func (s *Server) addPermisoTools(srv herramientas, write bool) {
	if s.Permisos != nil {
		addTool(s, srv, &mcp.Tool{Name: "permiso_pedir", Description: "Pide permiso a una persona para algo que su llave hace solo con permiso (ver la infraestructura, una acción con efecto…), o dice por qué al pedido que abrió una herramienta. La persona lo ve en «Para usted» y da permiso solo esta vez, mientras dure su cargo, siempre para esa app, o no. Una acción con efecto la pide la herramienta misma al llamarla. Espere la respuesta con permiso_esperar."}, s.permisoPedir)
		addTool(s, srv, &mcp.Tool{Name: "permiso_esperar", Description: "Espera la respuesta de una persona a su pedido de permiso (hasta 50 segundos por llamada) y vuelve en cuanto responde: sí (solo esta vez, mientras dure su cargo o siempre para esa app) o no. Si nadie ha respondido, vuelva a llamar. Úsela en vez de pedirle a la persona que le avise."}, s.permisoEsperar)
	}
	if s.Infra == nil || s.Plataforma == nil {
		return
	}
	addTool(s, srv, &mcp.Tool{Name: "infra_leer", Description: "La infraestructura de una aplicación, solo lectura: en el clúster sus pods (estado, condiciones, contenedores con su razón, reinicios), sus eventos recientes, el final de sus registros (también del contenedor anterior) y el rollout; en una computadora sus contenedores (estado, código de salida, reinicios) y sus registros. Solo esa aplicación, nunca secretos. Necesita el permiso de ver la infraestructura."}, s.infraLeer)
	addTool(s, srv, &mcp.Tool{Name: "corre_leer", Description: "Lo que corre donde despliega cada ambiente de una aplicación y ningún archivo de git describe, solo lectura: en el clúster los objetos de sus espacios de nombres que rendimiento no hizo (un CronJob hecho a mano); en una computadora los contenedores sin proyecto; y lo que pide atención: imágenes con avisos de seguridad, el certificado del clúster y el uso de cada ambiente. Nunca secretos ni valores de variables. Adoptar o quitar lo hace una persona desde la página de la aplicación. Necesita el permiso de ver la infraestructura."}, s.correLeer)
	addTool(s, srv, &mcp.Tool{Name: "copias_leer", Description: "Las copias de vista previa de una aplicación: la de cada solicitud de cambios, su rama, su salud, su dirección, sus pruebas y cuándo se va. Necesita el permiso de ver las copias."}, s.copiasLeer)
	if write {
		addTool(s, srv, &mcp.Tool{Name: "servicio_reiniciar", Description: "Reinicia un servicio de una aplicación (como kubectl rollout restart). Una acción con efecto: una persona la permite cada vez. Necesita un cargo abierto."}, s.servicioReiniciar)
		addTool(s, srv, &mcp.Tool{Name: "copia_rehacer", Description: "Vuelve a hacer la copia de vista previa de una solicitud de cambios con la última ejecución de su rama que pasó. Una acción con efecto: una persona la permite cada vez. Necesita un cargo abierto."}, s.copiaRehacer)
	}
}

// permisoPedir (permiso_pedir) asks a person for a permission, or gives
// the reason of a request a tool opened.
func (s *Server) permisoPedir(ctx context.Context, k store.AgentKey, in permisoPedirIn) (pedidoOut, error) {
	por := strings.TrimSpace(in.PorQue)
	switch {
	case por == "":
		return pedidoOut{}, errors.New("diga por qué: la persona lo lee para decidir")
	case LooksSecret(por) || LooksSecret(in.Que):
		return pedidoOut{}, errSecret
	}
	sujeto := store.SujetoLlave(k.ID)
	p := store.PermisoPedido{OrgID: k.OrgID, Sujeto: sujeto, Permiso: strings.TrimSpace(in.Permiso), App: strings.TrimSpace(in.App),
		Que: recortar(in.Que, 500), PorQue: recortar(por, 2000), Ventana: recortar(in.Ventana, 200), AskedBy: k.Name}
	if in.Pedido == 0 && p.Permiso == store.PermEffects {
		// A yes for an action with effect is for that very action; only the
		// tool knows it, and opens its own request (pedido 35 was approved
		// and unlocked nothing).
		return pedidoOut{}, errors.New("una acción con efecto no se pide aquí: llame a la herramienta que la hace (ejecucion_reintentar, ejecucion_lanzar…) y ella abre el pedido con la acción exacta; luego dígale por qué con permiso_pedir y ese número")
	}
	if in.Pedido > 0 {
		old, err := s.Permisos.PermisoPedidoDe(ctx, in.Pedido)
		if err != nil || old.Sujeto != sujeto || old.OrgID != k.OrgID {
			return pedidoOut{}, fmt.Errorf("no existe el pedido %d de esta llave", in.Pedido)
		}
		if old.AnsweredAt != nil {
			return pedidoOut{Pedido: old.ID, Permiso: old.Permiso, App: old.App, Estado: "respondido: " + old.Answer}, nil
		}
		p.Permiso, p.App, p.Accion, p.EncargoID = old.Permiso, old.App, old.Accion, old.EncargoID
	}
	if _, err := s.appFor(ctx, k, p.App); err != nil {
		return pedidoOut{}, err
	}
	if c, err := s.Store.OpenCargo(ctx, k.ID); err == nil {
		p.CargoID = &c.ID
	}
	got, err := s.Permisos.PedirPermiso(ctx, p)
	if errors.Is(err, store.ErrPermiso) {
		return pedidoOut{}, errors.New("el permiso es platform_read, infra_read, copies_read o effects")
	}
	if err != nil {
		return pedidoOut{}, err
	}
	return pedidoOut{Pedido: got.ID, Permiso: got.Permiso, App: got.App, Estado: "pedido: espera a una persona en «Para usted»"}, nil
}

// permisoEsperar (permiso_esperar) waits for a person's answer to one of
// the key's requests, up to 50 seconds a call, looking every half second.
func (s *Server) permisoEsperar(ctx context.Context, k store.AgentKey, in permisoEsperarIn) (RespuestaOut, error) {
	wait := time.Duration(in.Segundos) * time.Second
	if wait <= 0 || wait > 50*time.Second {
		wait = 50 * time.Second
	}
	deadline := time.Now().Add(wait)
	sujeto := store.SujetoLlave(k.ID)
	for {
		p, err := s.Permisos.PermisoPedidoDe(ctx, in.Pedido)
		if errors.Is(err, store.ErrNotFound) || err == nil && (p.Sujeto != sujeto || p.OrgID != k.OrgID) {
			return RespuestaOut{}, fmt.Errorf("no existe el pedido %d de esta llave", in.Pedido)
		}
		if err != nil {
			return RespuestaOut{}, err
		}
		if p.AnsweredAt != nil || !time.Now().Before(deadline) {
			return respuestaDe(p), nil
		}
		select {
		case <-ctx.Done():
			return respuestaDe(p), nil
		case <-time.After(s.pausaPermiso()):
		}
	}
}

// pausaPermiso is the wait between looks at a request: half a second, so
// an agent learns of a person's answer at once (short in tests).
func (s *Server) pausaPermiso() time.Duration {
	if s.PausaAprobacion > 0 {
		return s.PausaAprobacion
	}
	return 500 * time.Millisecond
}

// mirarPedidos watches the key's open requests while it waits for
// something else: when a person answers one, it calls despertar once and
// keeps the answers for the wait's reply.
type mirarPedidos struct {
	mu        sync.Mutex
	respuesta []RespuestaOut
	done      chan struct{}
}

func (s *Server) mirarPedidos(ctx context.Context, k store.AgentKey, despertar func()) *mirarPedidos {
	m := &mirarPedidos{done: make(chan struct{})}
	if s.Permisos == nil {
		close(m.done)
		return m
	}
	abiertos, err := s.Permisos.PedidosAbiertos(ctx, k.OrgID, store.SujetoLlave(k.ID))
	if err != nil || len(abiertos) == 0 {
		close(m.done)
		return m
	}
	go func() {
		defer close(m.done)
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(s.pausaPermiso()):
			}
			var got []RespuestaOut
			for _, p := range abiertos {
				if now, err := s.Permisos.PermisoPedidoDe(ctx, p.ID); err == nil && now.AnsweredAt != nil {
					got = append(got, respuestaDe(now))
				}
			}
			if len(got) > 0 {
				m.mu.Lock()
				m.respuesta = got
				m.mu.Unlock()
				despertar()
				return
			}
		}
	}()
	return m
}

// respondidos are the answers seen, once the watch stopped.
func (m *mirarPedidos) respondidos() []RespuestaOut {
	<-m.done
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.respuesta
}

func recortar(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// redactar leaves out the lines that look like a credential.
func redactar(s string) string {
	if !LooksSecret(s) {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if LooksSecret(l) {
			lines[i] = "(se omitió una línea que parece un secreto)"
		}
	}
	return strings.Join(lines, "\n")
}

// infraLeer (infra_leer) is an app's infrastructure, read-only.
func (s *Server) infraLeer(ctx context.Context, k store.AgentKey, in infraIn) (infraOut, error) {
	a, err := s.appFor(ctx, k, in.App)
	if err != nil {
		return infraOut{}, err
	}
	if in.Servicio != "" {
		found := false
		for _, svc := range a.Spec.Services {
			found = found || svc.Name == in.Servicio
		}
		if !found {
			return infraOut{}, fmt.Errorf("%s no tiene el servicio %s", a.Name, in.Servicio)
		}
	}
	que := "pods, eventos y rollout"
	if len(in.Que) > 0 {
		que = strings.Join(in.Que, ", ")
	}
	if in.Servicio != "" {
		que += ", servicio " + in.Servicio
	}
	if err := s.permitir(ctx, k, store.PermInfraRead, a, "", que); err != nil {
		return infraOut{}, err
	}
	m, err := s.Infra.MirarApp(ctx, a, destino.Mirar{Que: in.Que, Servicio: in.Servicio, Lineas: in.Lineas, Anterior: in.Anterior, Ventana: time.Duration(in.Minutos) * time.Minute})
	if err != nil {
		return infraOut{}, err
	}
	return infraOut{App: a.Name, Donde: m.Donde, Texto: redactar(m.Texto())}, nil
}

// correLeer (corre_leer) is what runs where the app deploys and git does
// not describe, read-only.
func (s *Server) correLeer(ctx context.Context, k store.AgentKey, in appIn) (copiasOut, error) {
	a, err := s.appFor(ctx, k, in.App)
	if err != nil {
		return copiasOut{}, err
	}
	if err := s.permitir(ctx, k, store.PermInfraRead, a, "", "lo que corre donde despliega y no está en git"); err != nil {
		return copiasOut{}, err
	}
	t, err := s.Infra.CorreTexto(ctx, a)
	if err != nil {
		return copiasOut{}, err
	}
	return copiasOut{App: a.Name, Texto: redactar(t)}, nil
}

// copiasLeer (copias_leer) is an app's preview copies.
func (s *Server) copiasLeer(ctx context.Context, k store.AgentKey, in appIn) (copiasOut, error) {
	a, err := s.appFor(ctx, k, in.App)
	if err != nil {
		return copiasOut{}, err
	}
	if err := s.permitir(ctx, k, store.PermCopiesRead, a, "", "sus copias de vista previa"); err != nil {
		return copiasOut{}, err
	}
	t, err := s.Infra.CopiasTexto(ctx, a)
	if err != nil {
		return copiasOut{}, err
	}
	return copiasOut{App: a.Name, Texto: redactar(t)}, nil
}

// servicioReiniciar (servicio_reiniciar) restarts a service, one use a person allowed.
func (s *Server) servicioReiniciar(ctx context.Context, k store.AgentKey, in reiniciarIn) (hechoOut, error) {
	if _, err := s.cargoFor(ctx, k); err != nil {
		return hechoOut{}, err
	}
	a, err := s.appFor(ctx, k, in.App)
	if err != nil {
		return hechoOut{}, err
	}
	svc := strings.TrimSpace(in.Servicio)
	if err := s.permitir(ctx, k, store.PermEffects, a, "restart:"+svc, "reiniciar el servicio "+svc); err != nil {
		return hechoOut{}, err
	}
	if err := s.Infra.ReiniciarServicio(ctx, a, svc); err != nil {
		return hechoOut{}, err
	}
	return hechoOut{App: a.Name, Hecho: "se reinició el servicio " + svc}, nil
}

// copiaRehacer (copia_rehacer) makes a pull request's copy again, one use a person allowed.
func (s *Server) copiaRehacer(ctx context.Context, k store.AgentKey, in rehacerIn) (hechoOut, error) {
	if _, err := s.cargoFor(ctx, k); err != nil {
		return hechoOut{}, err
	}
	a, err := s.appFor(ctx, k, in.App)
	if err != nil {
		return hechoOut{}, err
	}
	if err := s.permitir(ctx, k, store.PermEffects, a, "remake:"+strconv.Itoa(in.Solicitud), fmt.Sprintf("rehacer la copia de la solicitud #%d", in.Solicitud)); err != nil {
		return hechoOut{}, err
	}
	hecho, err := s.Infra.RehacerCopia(ctx, a, in.Solicitud, k.Name)
	if err != nil {
		return hechoOut{}, err
	}
	return hechoOut{App: a.Name, Hecho: hecho}, nil
}
