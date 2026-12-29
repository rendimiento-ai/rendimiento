package osv

import (
	"context"
	"io"
	"log/slog"
	"time"
)

// CargadorStore is what loading the uploaded dumps needs (the platform's
// database).
type CargadorStore interface {
	VolcadosOSV(ctx context.Context) ([]Volcado, error)
	TomarCargaOSV(ctx context.Context) (eco, por string, ok bool, err error)
	PartesOSV(ctx context.Context, eco string) io.Reader
	CargarVolcadoOSV(ctx context.Context, eco, por string, leer func(fila func(Fila) error) (time.Time, int, error)) (Volcado, error)
	FalloCargaOSV(ctx context.Context, eco, porque string) error
}

// DiasViejo is how many days old a dump may be before the mirror warns
// (OSV_ESPEJO_DIAS): osv.dev adds advisories every day.
const DiasViejo = 7

// Cargador reads the dumps people upload into the mirror, one at a time,
// and warns about the old ones: the control service runs it.
type Cargador struct {
	Store CargadorStore
	// Dias is how old a dump may be before it warns (DiasViejo when 0).
	Dias int
	// EnUso says the mirror at home answers the advisories. When osv.dev
	// does, a dump kept from before is read by nobody, and its age is no
	// problem of anyone.
	EnUso bool
	// AlDia, when set, hears that no dump in use is old, so the warnings of
	// before are closed.
	AlDia func(ctx context.Context, porque string)
	Log   *slog.Logger
	// Ahora is the clock (time.Now when nil).
	Ahora func() time.Time
}

// Run loads what was uploaded every 15 seconds, and looks for old dumps
// every 6 hours, until ctx ends.
func (c *Cargador) Run(ctx context.Context) {
	cargar := time.NewTicker(15 * time.Second)
	defer cargar.Stop()
	viejos := time.NewTicker(6 * time.Hour)
	defer viejos.Stop()
	c.AvisarViejos(ctx)
	for {
		c.CargarPendientes(ctx)
		select {
		case <-ctx.Done():
			return
		case <-cargar.C:
		case <-viejos.C:
			c.AvisarViejos(ctx)
		}
	}
}

// CargarPendientes loads every upload that waits.
func (c *Cargador) CargarPendientes(ctx context.Context) {
	for ctx.Err() == nil {
		eco, por, ok, err := c.Store.TomarCargaOSV(ctx)
		if err != nil {
			c.Log.Warn("osv mirror: looking for uploaded dumps", "err", err)
			return
		}
		if !ok {
			return
		}
		inicio := time.Now()
		v, err := c.Store.CargarVolcadoOSV(ctx, eco, por, func(fila func(Fila) error) (time.Time, int, error) {
			return LeerVolcado(c.Store.PartesOSV(ctx, eco), eco, fila)
		})
		if err != nil {
			c.Log.Warn("osv mirror: a dump could not be loaded", "ecosystem", eco, "err", err)
			if err := c.Store.FalloCargaOSV(context.WithoutCancel(ctx), eco, err.Error()); err != nil {
				c.Log.Warn("osv mirror: recording a failed load", "ecosystem", eco, "err", err)
			}
			continue
		}
		c.Log.Info("osv mirror: dump loaded", "ecosystem", eco, "date", v.Fecha.Format(time.DateOnly), "advisories", v.Avisos,
			"by", por, "took", time.Since(inicio).Round(time.Second))
		c.AvisarViejos(ctx) // a newer dump closes the warning now, not in hours
	}
}

// Viejos are the dumps in use older than the days allowed, at now.
func Viejos(vs []Volcado, dias int, now time.Time) []Volcado {
	if dias <= 0 {
		dias = DiasViejo
	}
	var out []Volcado
	for _, v := range vs {
		if v.Avisos > 0 && !v.Fecha.IsZero() && now.Sub(v.Fecha) > time.Duration(dias)*24*time.Hour {
			out = append(out, v)
		}
	}
	return out
}

// MsgVolcadoViejo is the warning of an old dump in use.
const MsgVolcadoViejo = "osv mirror: a dump is old; upload a newer one on the Environment page"

// AvisarViejos warns, once per old dump, on the Problems page and the
// bell (a warning of the platform's log): an old mirror misses the newest
// advisories, so a review against it can look cleaner than it is. It says
// nothing of dumps nobody reads (EnUso).
func (c *Cargador) AvisarViejos(ctx context.Context) {
	if !c.EnUso {
		c.alDia(ctx, "the advisories come from outside the mirror: its dumps are not in use")
		return
	}
	vs, err := c.Store.VolcadosOSV(ctx)
	if err != nil {
		c.Log.Warn("osv mirror: reading its dumps", "err", err)
		return
	}
	now := time.Now()
	if c.Ahora != nil {
		now = c.Ahora()
	}
	viejos := Viejos(vs, c.Dias, now)
	if len(viejos) == 0 {
		c.alDia(ctx, "no dump in use is old")
	}
	for _, v := range viejos {
		c.Log.Warn(MsgVolcadoViejo, "ecosystem", v.Ecosistema,
			"date", v.Fecha.Format(time.DateOnly), "days", int(now.Sub(v.Fecha).Hours()/24))
	}
}

func (c *Cargador) alDia(ctx context.Context, porque string) {
	if c.AlDia != nil {
		c.AlDia(ctx, porque)
	}
}
