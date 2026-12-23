package platform

// «Lo que corre ahí» (encargo 162, GitOps 6/7): what runs where each of an
// app's environments deploys, read-only, beside what git says: the objects
// in its namespaces rendimiento did not make, this computer's containers
// of no project, and what asks for attention (images with security
// advisories, the cluster's certificate, the environments' use). Never a
// Secret, never an env value. Adopting and removing happen only when a
// person asks, one object at a time.

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/certificado"
	"github.com/rendimiento-ai/rendimiento/internal/destino"
	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/motor"
	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// CorreVista is what runs where the app deploys.
type CorreVista struct {
	// Donde is "cluster", "computer" or "" (the platform deploys nowhere).
	Donde     string          `json:"donde"`
	Ambientes []CorreAmbiente `json:"ambientes,omitempty"`
	// Sueltos are this computer's containers of no project, and Nuestros
	// how many rendimiento made for its apps.
	Sueltos  []destino.Suelto `json:"sueltos,omitempty"`
	Nuestros int              `json:"nuestros,omitempty"`
	// Adopciones are the adoptions whose pull request is still open.
	Adopciones []store.Adopcion `json:"adopciones,omitempty"`
	Avisos     []AvisoCorre     `json:"avisos,omitempty"`
	// Servidores are what runs on the servers of one's own the app's
	// environments run on (encargo 163): their containers of no project and
	// their systemd services.
	Servidores []CorreEnServidor `json:"servidores,omitempty"`
	// Destino says where adopting writes: the app's repository, or in Git
	// manda the configuration repository.
	Destino string   `json:"destino"`
	Notas   []string `json:"notas,omitempty"`
}

// CorreAmbiente is what runs in one environment's namespace.
type CorreAmbiente struct {
	Ambiente string `json:"ambiente"`
	destino.Corre
	Uso *destino.Uso `json:"uso,omitempty"`
}

// CorreEnServidor is what runs on one server, and the environments of the
// app that run there.
type CorreEnServidor struct {
	destino.CorreServidor
	Ambientes []string `json:"ambientes"`
	Error     string   `json:"error,omitempty"`
}

// Kinds of attention.
const (
	AvisoSeguridad   = "seguridad"   // an image's version has advisories
	AvisoSinRevisar  = "sin-revisar" // an image could not be looked up
	AvisoCertificado = "certificado" // when the cluster's certificate expires
)

// AvisoCorre is one thing that asks for attention.
type AvisoCorre struct {
	Tipo string `json:"tipo"`
	// Nivel is "ok", "atencion" or "urgente".
	Nivel     string      `json:"nivel"`
	Imagen    string      `json:"imagen,omitempty"`
	Paquete   string      `json:"paquete,omitempty"`
	Version   string      `json:"version,omitempty"`
	Ambientes []string    `json:"ambientes,omitempty"`
	Avisos    []osv.Aviso `json:"avisos,omitempty"`
	// Motivo says why an image was not looked up: "sin-version" (latest,
	// or a digest), "consulta" (OSV did not answer), "apagado" (nothing
	// external).
	Motivo string     `json:"motivo,omitempty"`
	Vence  *time.Time `json:"vence,omitempty"`
	Dias   int        `json:"dias,omitempty"`
	// K3s says the cluster is k3s, whose renewal steps the page shows.
	K3s bool `json:"k3s,omitempty"`
	// Propias counts the images built by rendimiento, which the security
	// review of each run looks at, not this.
	Propias int `json:"propias,omitempty"`
	// Servidor and Servicio say, for a system package, which server and
	// which of its systemd services run it (pendiente 348); Imagen is
	// empty then.
	Servidor string `json:"servidor,omitempty"`
	Servicio string `json:"servicio,omitempty"`
}

var (
	// ErrNoAdoptable: not a kind rendimiento.yaml can describe.
	ErrNoAdoptable = errors.New(M("rendimiento.yaml can describe a CronJob, a Deployment or a container; this is shown, not adopted"))
	// ErrYaEsNuestro: rendimiento made the object, or it is not there.
	ErrYaEsNuestro = errors.New(M("that object is rendimiento's already, or it is no longer there"))
	// ErrAdoptando: a pull request to adopt it is open already.
	ErrAdoptando = errors.New(M("a pull request to adopt it is open already"))
	// ErrSueltoSoloAqui: removing is for this computer's containers.
	ErrSueltoSoloAqui = errors.New(M("only a container of no project on this computer can be removed from here"))
)

// LoQueCorre reads what runs where the app's environments deploy.
func (p *Platform) LoQueCorre(ctx context.Context, app *store.App) (*CorreVista, error) {
	v := &CorreVista{Destino: app.Repo}
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if g.Manda() {
		v.Destino = g.Repo
	}
	adopciones, err := p.Store.Adopciones(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	imagenes := map[string][]string{} // image → environments
	ambs := p.ambientesDe(ctx, app)
	enServidor := map[string][]string{} // server → its environments
	var aqui []string                   // the environments that run where the platform does
	for _, amb := range ambs {
		if d := p.destinoDe(app, amb); d.Tipo == "servidor" {
			enServidor[d.Servidor] = append(enServidor[d.Servidor], amb)
		} else {
			aqui = append(aqui, amb)
		}
	}
	switch t := p.Target().(type) {
	case destino.Kubernetes:
		v.Donde = "cluster"
		for _, amb := range aqui {
			ns := p.destinoDe(app, amb).Namespace
			c, err := t.Corre(ctx, ns)
			if err != nil {
				v.Notas = append(v.Notas, M("%s could not be read: %s", amb, err.Error()))
				continue
			}
			ca := CorreAmbiente{Ambiente: amb, Corre: c}
			if u, err := t.Uso(ctx, ns); err == nil {
				ca.Uso = u
			}
			for _, i := range c.Imagenes {
				imagenes[i] = append(imagenes[i], amb)
			}
			v.Ambientes = append(v.Ambientes, ca)
		}
		if a := p.avisoCertificado(ctx, t); a != nil {
			v.Avisos = append(v.Avisos, *a)
		}
	case *destino.Local:
		v.Donde = "computer"
		existe, err := p.appsQueExisten(ctx)
		if err != nil {
			return nil, err
		}
		s, n, err := t.Sueltos(ctx, existe)
		if err != nil {
			v.Notas = append(v.Notas, M("this computer's containers could not be read: %s", err.Error()))
		}
		v.Sueltos, v.Nuestros = s, n
		for _, c := range s {
			imagenes[c.Imagen] = append(imagenes[c.Imagen], "")
		}
	}
	servidores := make([]string, 0, len(enServidor))
	for s := range enServidor {
		servidores = append(servidores, s)
	}
	sort.Strings(servidores)
	for _, s := range servidores {
		cs := CorreEnServidor{Ambientes: enServidor[s]}
		c, err := p.CorreServidor(ctx, s)
		cs.CorreServidor = c
		cs.Servidor = s
		if err != nil {
			cs.Error = err.Error()
		}
		for _, img := range c.Imagenes {
			imagenes[img] = append(imagenes[img], enServidor[s]...)
		}
		v.Servidores = append(v.Servidores, cs)
	}
	v.Adopciones = p.adopcionesVivas(ctx, app, v, adopciones)
	v.Avisos = append(append(p.avisosSeguridad(ctx, imagenes), p.avisosPaquetes(ctx, v.Servidores)...), v.Avisos...)
	return v, nil
}

// adopcionesVivas forgets the adoptions whose object is no longer outside
// git (the release after the merge took it over, or it is gone).
func (p *Platform) adopcionesVivas(ctx context.Context, app *store.App, v *CorreVista, as []store.Adopcion) []store.Adopcion {
	if v.Donde == "" {
		return as
	}
	fuera := map[string]bool{}
	for _, a := range v.Ambientes {
		for _, x := range a.Ajenos {
			fuera[a.Ambiente+"/"+x.Tipo+"/"+x.Nombre] = true
		}
	}
	for _, s := range v.Sueltos {
		fuera["/"+destino.TipoContenedor+"/"+s.Nombre] = true
	}
	leidos := map[string]bool{}
	sinLeer := map[string]bool{} // a kind that could not be read says nothing of its objects
	for _, a := range v.Ambientes {
		leidos[a.Ambiente] = true
		for _, s := range a.SinLeer {
			sinLeer[a.Ambiente+"/"+s.Tipo] = true
		}
	}
	for _, cs := range v.Servidores {
		if cs.Error != "" {
			continue
		}
		for _, amb := range cs.Ambientes {
			leidos[amb] = true
			for _, x := range cs.Sueltos {
				fuera[amb+"/"+destino.TipoContenedor+"/"+x.Nombre] = true
			}
		}
	}
	var out []store.Adopcion
	for _, a := range as {
		visto := (a.Ambiente == "" && v.Donde == "computer") || (leidos[a.Ambiente] && !sinLeer[a.Ambiente+"/"+a.Tipo])
		if visto && !fuera[a.Ambiente+"/"+a.Tipo+"/"+a.Nombre] {
			if err := p.Store.TerminarAdopcion(ctx, a.ID); err != nil {
				p.Log.Warn("lo que corre: forgetting an adoption", "app", app.Name, "err", err)
			}
			continue
		}
		out = append(out, a)
	}
	return out
}

// appsQueExisten says whether an app, or one of its environments, exists.
func (p *Platform) appsQueExisten(ctx context.Context) (func(string) bool, error) {
	apps, err := p.Store.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	nombres := map[string]bool{}
	for _, a := range apps {
		nombres[a.Name] = true
		for _, amb := range a.Spec.EnvironmentNames() {
			nombres[EnvironmentName(a.Name, amb)] = true
		}
	}
	return func(n string) bool { return nombres[n] }, nil
}

// AdoptarCorre opens the pull request that adds to the app's
// rendimiento.yaml an object found outside git in the environment amb
// (amb "" for a container of no project on this computer). Merging it, and
// the release that follows, is what adopts: the controller takes the
// object over in place.
func (p *Platform) AdoptarCorre(ctx context.Context, app *store.App, amb, tipo, nombre, by string) (*store.Adopcion, error) {
	if !destino.Adoptable(tipo) {
		return nil, ErrNoAdoptable
	}
	abiertas, err := p.Store.Adopciones(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	for _, a := range abiertas {
		if a.Ambiente == amb && a.Tipo == tipo && a.Nombre == nombre {
			return nil, ErrAdoptando
		}
	}
	var ad gitops.Adopcion
	donde := ""
	if srv := servidorDe(app.Spec, amb); amb != "" && srv != "" {
		// A container on the server an environment runs on (encargo 163).
		if tipo != destino.TipoContenedor {
			return nil, ErrNoAdoptable
		}
		f, err := p.formaEnServidor(ctx, srv, nombre)
		if err != nil {
			return nil, err
		}
		if ad, err = gitops.AdoptarContenedor(nombre, f); err != nil {
			return nil, err
		}
		donde = M("the server %s", srv)
		return p.abrirAdopcion(ctx, app, amb, tipo, nombre, donde, ad, by)
	}
	switch t := p.Target().(type) {
	case destino.Kubernetes:
		if tipo == destino.TipoContenedor || amb == "" {
			return nil, ErrNoAdoptable
		}
		if !p.tieneAmbiente(ctx, app, amb) {
			return nil, ErrNoEnvironment
		}
		ns := p.destinoDe(app, amb).Namespace
		donde = M("the namespace %s", ns)
		switch tipo {
		case destino.TipoCronJob:
			cj, err := t.CronJobDe(ctx, ns, nombre)
			if err != nil || hechoPorRendimiento(cj.Labels, len(cj.OwnerReferences)) {
				return nil, ErrYaEsNuestro
			}
			if ad, err = gitops.AdoptarCronJob(cj); err != nil {
				return nil, err
			}
		case destino.TipoDeployment:
			d, err := t.DeploymentDe(ctx, ns, nombre)
			if err != nil || hechoPorRendimiento(d.Labels, len(d.OwnerReferences)) {
				return nil, ErrYaEsNuestro
			}
			if ad, err = gitops.AdoptarDeployment(d); err != nil {
				return nil, err
			}
		}
	case *destino.Local:
		if tipo != destino.TipoContenedor {
			return nil, ErrNoAdoptable
		}
		amb = ""
		existe, err := p.appsQueExisten(ctx)
		if err != nil {
			return nil, err
		}
		f, err := t.FormaSuelto(ctx, nombre, existe)
		if err != nil {
			if errors.Is(err, destino.ErrDeProyecto) {
				return nil, ErrYaEsNuestro
			}
			return nil, err
		}
		if ad, err = gitops.AdoptarContenedor(nombre, f); err != nil {
			return nil, err
		}
		donde = M("this computer")
	default:
		return nil, destino.ErrSinMirar
	}
	return p.abrirAdopcion(ctx, app, amb, tipo, nombre, donde, ad, by)
}

// formaEnServidor is how a container of no project on a server was made.
func (p *Platform) formaEnServidor(ctx context.Context, srv, nombre string) (motor.Forma, error) {
	l, err := p.servidorLocal(ctx, srv)
	if err != nil {
		return motor.Forma{}, err
	}
	existe, err := p.appsQueExisten(ctx)
	if err != nil {
		return motor.Forma{}, err
	}
	f, err := l.FormaSuelto(ctx, nombre, existe)
	if errors.Is(err, destino.ErrDeProyecto) {
		return motor.Forma{}, ErrYaEsNuestro
	}
	return f, err
}

// abrirAdopcion opens the pull request that adds ad to the app's
// rendimiento.yaml, and keeps it.
func (p *Platform) abrirAdopcion(ctx context.Context, app *store.App, amb, tipo, nombre, donde string, ad gitops.Adopcion, by string) (*store.Adopcion, error) {
	repo, rama, archivo, propio, err := p.dondeAdoptar(ctx, app, amb)
	if err != nil {
		return nil, err
	}
	raw, err := p.repos(app).FileAt(ctx, app.InstallationID, repo, archivo, rama)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", archivo, err)
	}
	nuevo, err := gitops.AgregarAlSpec(raw, ad)
	if errors.Is(err, gitops.ErrYaDescrito) {
		return nil, errors.New(M("%s already has an entry named %s: rename one of them first", archivo, ad.Nombre()))
	}
	if err != nil {
		return nil, err
	}
	branch := fmt.Sprintf("rendimiento/adoptar-%s-%s-%d", strings.ToLower(tipo), ad.Nombre(), time.Now().Unix())
	title := M("Adopt the %s %s into rendimiento", tipo, nombre)
	var b strings.Builder
	b.WriteString(M("The %s %s runs in %s and no file described it. This adds it to %s; once it is merged, the release that follows takes it over in place, without starting it again.", tipo, nombre, donde, archivo))
	if amb != "" && amb != spec.Production && !propio {
		b.WriteString("\n\n" + M("It was found in %s, and rendimiento.yaml describes every environment: if it should run only there, change it before merging.", amb))
	}
	if len(ad.Fuera) > 0 {
		b.WriteString("\n\n" + M("Left out, for a person to finish:"))
		for _, f := range ad.Fuera {
			b.WriteString("\n- " + f)
		}
	}
	b.WriteString("\n\n" + M("Opened from rendimiento by %s.", by))
	opened, err := p.repos(app).OpenPR(ctx, app.InstallationID, repo, rama, branch, title, b.String(), map[string]string{archivo: string(nuevo)})
	if err != nil {
		return nil, err
	}
	a := &store.Adopcion{AppID: app.ID, Ambiente: amb, Tipo: tipo, Nombre: nombre, Entrada: ad.Nombre(), Numero: opened.Number, URL: opened.HTMLURL, Por: by}
	if err := p.Store.GuardarAdopcion(ctx, a); err != nil {
		return nil, err
	}
	p.Log.Info("lo que corre: pull request to adopt", "app", app.Name, "ambiente", amb, "tipo", tipo, "nombre", nombre, "pull", opened.Number)
	return a, nil
}

func (p *Platform) tieneAmbiente(ctx context.Context, app *store.App, amb string) bool {
	for _, a := range p.ambientesDe(ctx, app) {
		if a == amb {
			return true
		}
	}
	return false
}

// dondeAdoptar is the rendimiento.yaml adopting changes: the app's own,
// on its default branch; in Git manda the configuration repository's
// (base/rendimiento.yaml, or the environment's own in ramas and repos:
// propio says the file is that environment's alone).
func (p *Platform) dondeAdoptar(ctx context.Context, app *store.App, amb string) (repo, rama, archivo string, propio bool, err error) {
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil {
		return "", "", "", false, err
	}
	if !g.Manda() {
		return app.Repo, app.DefaultBranch, spec.FileName, false, nil
	}
	if amb == "" {
		amb = spec.Production
	}
	s := gitops.SitioDe(*g, amb)
	return s.Repo, s.Rama, s.Base(), s.Forma != store.FormaCarpetas, nil
}

// hechoPorRendimiento: rendimiento's label, or another object owns it.
func hechoPorRendimiento(labels map[string]string, owners int) bool {
	return labels[render.LabelManagedBy] == render.ManagedBy || owners > 0
}

// QuitarSuelto removes a container of no project on this computer. The
// caller has had a person confirm it by typing its name.
func (p *Platform) QuitarSuelto(ctx context.Context, nombre string) error {
	l, ok := p.Target().(*destino.Local)
	if !ok {
		return ErrSueltoSoloAqui
	}
	existe, err := p.appsQueExisten(ctx)
	if err != nil {
		return err
	}
	if err := l.QuitarSuelto(ctx, nombre, existe); err != nil {
		if errors.Is(err, destino.ErrDeProyecto) {
			return errors.New(M("%s belongs to a project: it goes with the project", nombre))
		}
		return err
	}
	p.Log.Info("lo que corre: removed a container of no project", "contenedor", nombre)
	return nil
}

// --- Attention ---

// paquetesOSV are well-known images and their package in OSV's Bitnami
// ecosystem, which follows the upstream versions the images are tagged
// with. Other images are not looked up here: rendimiento's own builds are
// looked at by each run's security review.
var paquetesOSV = map[string]string{
	"postgres": "postgresql", "postgresql": "postgresql", "redis": "redis", "valkey": "valkey",
	"nginx": "nginx", "mysql": "mysql", "mariadb": "mariadb", "mongo": "mongodb", "mongodb": "mongodb",
	"memcached": "memcached", "rabbitmq": "rabbitmq", "grafana": "grafana", "prometheus": "prometheus",
	"traefik": "traefik", "minio": "minio", "keycloak": "keycloak", "elasticsearch": "elasticsearch",
	"kibana": "kibana", "haproxy": "haproxy", "etcd": "etcd", "consul": "consul", "vault": "vault",
	"node": "node", "python": "python", "golang": "go", "php": "php", "tomcat": "tomcat",
	"wordpress": "wordpress", "ghost": "ghost", "gitea": "gitea", "jenkins": "jenkins",
}

var versionImagen = regexp.MustCompile(`^v?(\d+(?:\.\d+){0,3})`)

// paqueteDe is an image's OSV package and version ("" when it is not a
// well-known image); sinVersion says it has no version to look up
// (latest, or only a digest).
func paqueteDe(imagen string) (paquete, version string, sinVersion bool) {
	ref, _, _ := strings.Cut(imagen, "@")
	repo, tag := ref, ""
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		repo, tag = ref[:i], ref[i+1:]
	}
	nombre := repo[strings.LastIndex(repo, "/")+1:]
	paquete = paquetesOSV[nombre]
	if paquete == "" {
		return "", "", false
	}
	m := versionImagen.FindStringSubmatch(tag)
	if m == nil {
		return paquete, "", true
	}
	return paquete, m[1], false
}

type osvCache struct {
	mu     sync.Mutex
	avisos map[string]osvVisto
}

type osvVisto struct {
	avisos []osv.Aviso
	cuando time.Time
}

var cacheOSV = &osvCache{avisos: map[string]osvVisto{}}

const osvDura = 6 * time.Hour

// avisosSeguridad looks up the advisories on the well-known images that
// run, at most every six hours each.
func (p *Platform) avisosSeguridad(ctx context.Context, imagenes map[string][]string) []AvisoCorre {
	var out []AvisoCorre
	propias := 0
	var qs []osv.Consulta
	var pend []AvisoCorre
	for img, ambs := range imagenes {
		pq, ver, sinVer := paqueteDe(img)
		ambs = sinVacios(ambs)
		switch {
		case pq == "":
			propias++
			continue
		case sinVer:
			out = append(out, AvisoCorre{Tipo: AvisoSinRevisar, Nivel: "atencion", Imagen: img, Paquete: pq, Ambientes: ambs, Motivo: "sin-version"})
			continue
		}
		a := AvisoCorre{Imagen: img, Paquete: pq, Version: ver, Ambientes: ambs}
		cacheOSV.mu.Lock()
		c, ok := cacheOSV.avisos[pq+"@"+ver]
		cacheOSV.mu.Unlock()
		if ok && time.Since(c.cuando) < osvDura {
			out = append(out, conAvisos(a, c.avisos))
			continue
		}
		qs = append(qs, osv.Consulta{Ecosistema: "Bitnami", Paquete: pq, Version: ver})
		pend = append(pend, a)
	}
	if len(qs) > 0 {
		var res [][]osv.AvisoLote
		var err error
		if p.OSV == nil {
			err = errors.New("off")
		} else {
			res, err = p.OSV.Lote(ctx, qs)
		}
		for i, a := range pend {
			if err != nil || i >= len(res) {
				a.Tipo, a.Nivel, a.Motivo = AvisoSinRevisar, "atencion", "consulta"
				if p.OSV == nil {
					a.Motivo = "apagado"
				}
				out = append(out, a)
				continue
			}
			var avisos []osv.Aviso
			for _, l := range res[i] {
				avisos = append(avisos, l.Aviso)
			}
			cacheOSV.mu.Lock()
			cacheOSV.avisos[a.Paquete+"@"+a.Version] = osvVisto{avisos: avisos, cuando: time.Now()}
			cacheOSV.mu.Unlock()
			out = append(out, conAvisos(a, avisos))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tipo != out[j].Tipo {
			return out[i].Tipo < out[j].Tipo
		}
		return out[i].Imagen < out[j].Imagen
	})
	if propias > 0 {
		out = append(out, AvisoCorre{Tipo: AvisoSinRevisar, Nivel: "ok", Motivo: "propias", Propias: propias})
	}
	return out
}

func conAvisos(a AvisoCorre, avisos []osv.Aviso) AvisoCorre {
	a.Tipo, a.Avisos, a.Nivel = AvisoSeguridad, avisos, "ok"
	for _, x := range avisos {
		a.Nivel = "atencion"
		if x.Severidad == "critical" || x.Severidad == "high" {
			a.Nivel = "urgente"
			break
		}
	}
	return a
}

func sinVacios(ss []string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// The cluster's certificate (Ruta 299): k3s issues it for a year. Seen
// from inside the cluster, the API server's certificate expires with the
// administrator's kubeconfig, so its date is the warning. Environment
// reads the same one; when to warn is internal/certificado's.
var (
	certMu    sync.Mutex
	certVisto time.Time
	certVence time.Time
	certLeer  = certificadoDelServidor
	certDura  = time.Hour
)

// certificadoDelServidor reads when the API server's certificate expires,
// with a TLS greeting to kubernetes.default (no trust is given to it: only
// its date is read).
func certificadoDelServidor(ctx context.Context) (time.Time, error) {
	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	if host == "" {
		return time.Time{}, errors.New("not in a cluster")
	}
	if port == "" {
		port = "443"
	}
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{InsecureSkipVerify: true}} //nolint:gosec // only the date is read
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return time.Time{}, err
	}
	defer conn.Close()
	certs := conn.(*tls.Conn).ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return time.Time{}, errors.New("no certificate")
	}
	return certs[0].NotAfter, nil
}

func (p *Platform) avisoCertificado(ctx context.Context, k destino.Kubernetes) *AvisoCorre {
	certMu.Lock()
	if time.Since(certVisto) > certDura {
		if v, err := certLeer(ctx); err == nil {
			certVence = v
		} else {
			certVence = time.Time{}
		}
		certVisto = time.Now()
	}
	vence := certVence
	certMu.Unlock()
	if vence.IsZero() {
		return nil
	}
	now, k3s := time.Now(), k.EsK3s(ctx)
	return &AvisoCorre{Tipo: AvisoCertificado, Nivel: certificado.Nivel(k3s, vence, now), Vence: &vence, Dias: certificado.Dias(vence, now), K3s: k3s}
}

// CorreTexto is what runs where the app deploys and git does not
// describe, as text for a model (corre_leer).
func (a AgentInfra) CorreTexto(ctx context.Context, app *store.App) (string, error) {
	v, err := a.P.LoQueCorre(ctx, app)
	if err != nil {
		return "", err
	}
	return v.Texto(app.Name), nil
}

// Texto is the view as text for a model.
func (v *CorreVista) Texto(app string) string {
	var b strings.Builder
	switch v.Donde {
	case "cluster":
		fmt.Fprintf(&b, "What runs where %s deploys, in the cluster, beside what its git describes:\n", app)
	case "computer":
		fmt.Fprintf(&b, "Containers on this computer that belong to no project (%d belong to rendimiento's apps):\n", v.Nuestros)
	default:
		return "This platform deploys nowhere it can read.\n"
	}
	for _, a := range v.Ambientes {
		fmt.Fprintf(&b, "\n%s (namespace %s): %d objects of rendimiento's", a.Ambiente, a.Espacio, a.Nuestros)
		if a.Uso != nil {
			fmt.Fprintf(&b, "; its pods ask for %s CPU (%d%% of the cluster) and %s memory (%d%%)", a.Uso.CPU, a.Uso.PctCPU, a.Uso.Memoria, a.Uso.PctMemoria)
		}
		b.WriteString("\n")
		if len(a.Ajenos) == 0 && len(a.SinLeer) == 0 {
			b.WriteString("- nothing outside git\n")
		}
		for _, x := range a.Ajenos {
			fmt.Fprintf(&b, "- outside git: %s %s", x.Tipo, x.Nombre)
			if x.Detalle != "" {
				fmt.Fprintf(&b, " (%s)", x.Detalle)
			}
			if len(x.Imagenes) > 0 {
				fmt.Fprintf(&b, ", images %s", strings.Join(x.Imagenes, ", "))
			}
			if !destino.Adoptable(x.Tipo) {
				b.WriteString("; rendimiento.yaml cannot describe this kind")
			}
			b.WriteString("\n")
		}
		for _, s := range a.SinLeer {
			if s.Permiso {
				fmt.Fprintf(&b, "- not known: %s objects (the cluster does not let rendimiento list them; an administrator applies the platform's permissions again with make deploy, or helm upgrade with the chart)\n", s.Tipo)
				continue
			}
			fmt.Fprintf(&b, "- not known: %s objects (%s)\n", s.Tipo, s.Error)
		}
	}
	for _, s := range v.Sueltos {
		fmt.Fprintf(&b, "- %s, image %s, %s", s.Nombre, s.Imagen, s.Estado)
		if s.De != "" {
			fmt.Fprintf(&b, " (made for %s, an app that is gone)", s.De)
		}
		b.WriteString("\n")
	}
	if v.Donde == "computer" && len(v.Sueltos) == 0 {
		b.WriteString("- none\n")
	}
	for _, a := range v.Adopciones {
		fmt.Fprintf(&b, "\nBeing adopted: %s %s, pull request #%d (%s), opened by %s\n", a.Tipo, a.Nombre, a.Numero, a.URL, a.Por)
	}
	if len(v.Avisos) > 0 {
		b.WriteString("\nAttention:\n")
	}
	for _, a := range v.Avisos {
		switch a.Tipo {
		case AvisoSeguridad:
			if len(a.Avisos) == 0 {
				fmt.Fprintf(&b, "- %s (%s %s): no known advisories\n", a.Imagen, a.Paquete, a.Version)
				continue
			}
			var ids []string
			for _, x := range a.Avisos {
				ids = append(ids, x.ID+" "+x.Severidad)
			}
			fmt.Fprintf(&b, "- %s (%s %s): %d advisories: %s\n", a.Imagen, a.Paquete, a.Version, len(a.Avisos), strings.Join(ids, ", "))
		case AvisoSinRevisar:
			if a.Motivo == "propias" {
				fmt.Fprintf(&b, "- %d images built by rendimiento: each run's security review looks at them\n", a.Propias)
				continue
			}
			fmt.Fprintf(&b, "- %s: not looked up (%s)\n", a.Imagen, a.Motivo)
		case AvisoCertificado:
			fmt.Fprintf(&b, "- the cluster's certificate expires on %s, in %d days", a.Vence.UTC().Format("2006-01-02"), a.Dias)
			if a.K3s {
				b.WriteString(" (k3s: restarting k3s renews it with less than 120 days left, 90 before its May 2025 releases)")
			}
			b.WriteString("\n")
		}
	}
	for _, n := range v.Notas {
		fmt.Fprintf(&b, "\n(%s)", n)
	}
	return b.String()
}
