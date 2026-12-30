package environment

import (
	"context"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/espejos"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// guiaEspejos is the book's page on the check.
const guiaEspejos = "environment/espejos/#checking-it"

// checkEspejos: each package mirror serves a package's file, and each image
// mirror answers. Builds use them always, so a broken one fails them with an
// error that does not name it. Only with a mirror set up.
func (c *Checker) checkEspejos(ctx context.Context) Check {
	ch := Check{ID: "mirrors", Name: M("Package and image mirrors"), Category: CatBuild, Status: OK, Guide: guiaEspejos}
	// Asked at most once a minute, and apart from the report's 5 seconds:
	// the first time, a mirror fetches the package from outside.
	c.espejosOnce.Do(func() {
		c.espejos.TTL, c.espejos.Stale, c.espejos.Build, c.espejos.Parallel = time.Minute, reportStale, espejos.Plazo, 1
		c.espejos.Wait = 4 * time.Second
	})
	got, err := c.espejos.Get(ctx, struct{}{}, func(ctx context.Context) ([]espejos.Resultado, error) {
		return c.Config.Espejos(ctx), nil
	})
	if err != nil {
		ch.Summary = M("being checked: look again in a moment")
		return ch
	}
	malos := 0
	for _, r := range got {
		switch {
		case r.Err != nil:
			malos++
			ch.Details = append(ch.Details, M("%s: does not serve (%s) — %s", r.Espejo, r.Err.Error(), r.Donde))
		case r.Paquete == "":
			ch.Details = append(ch.Details, M("%s: answers — %s", r.Espejo, r.Donde))
		default:
			ch.Details = append(ch.Details, M("%s: served %s — %s", r.Espejo, r.Paquete, r.Donde))
		}
	}
	if malos == 0 {
		ch.Summary = M("the %d mirrors serve", len(got))
		return ch
	}
	ch.Status = Error
	ch.Summary = M("%d of %d mirrors do not serve: the builds that use them can fail", malos, len(got))
	ch.Fix = M("Look at the pods of the mirror that fails (kubectl get pods -n espejos) and at its log. To build without it meanwhile, empty its ESPEJO_* variable in the rendimiento ConfigMap and restart the platform: packages come from outside again.")
	return ch
}
