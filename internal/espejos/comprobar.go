package espejos

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// Resultado is what one mirror did when asked for a package.
type Resultado struct {
	Espejo  string // npm, Go, pip, Maven, or the image registries it stands in for
	Donde   string // its address
	Paquete string // what was asked for ("" for images: only that it answers)
	Err     error
}

// Small packages that never change, one for each kind of mirror.
const (
	paqueteNPM   = "is-number/7.0.0"
	paqueteGo    = "rsc.io/quote/@v/v1.5.2.zip"
	paquetePIP   = "six"
	paqueteMaven = "org/hamcrest/hamcrest-core/1.3/hamcrest-core-1.3.jar"
)

// How the files start: an error page with a 200 is not a package.
var (
	esZip  = []byte("PK")
	esGzip = []byte{0x1f, 0x8b}
)

// Comprobar asks each mirror set up for a small package and downloads it as
// a build would: a mirror can answer, and even list a package, and still not
// serve its file. An image mirror is only asked whether it answers. The
// mirrors are asked at the same time; the results keep their order.
func (e Espejos) Comprobar(ctx context.Context, c *http.Client) []Resultado {
	var out []Resultado
	var pruebas []func() error
	mas := func(espejo, donde, paquete string, f func() error) {
		out = append(out, Resultado{Espejo: espejo, Donde: donde, Paquete: paquete})
		pruebas = append(pruebas, f)
	}
	if e.NPM != "" {
		mas("npm", e.NPM, paqueteNPM, func() error { return probarNPM(ctx, c, e.NPM) })
	}
	if e.Go != "" {
		mas("Go", e.Go, paqueteGo, func() error { return archivo(ctx, c, unir(e.Go, paqueteGo), esZip) })
	}
	if e.PIP != "" {
		mas("pip", e.PIP, paquetePIP, func() error { return probarPIP(ctx, c, e.PIP) })
	}
	if e.Maven != "" {
		mas("Maven", e.Maven, paqueteMaven, func() error { return archivo(ctx, c, unir(e.Maven, paqueteMaven), esZip) })
	}
	porDonde := map[string][]string{} // one mirror can stand in for several registries
	var donde []string
	for _, r := range e.Registros() {
		d := e.Imagenes[r]
		if !slices.Contains(donde, d) {
			donde = append(donde, d)
		}
		porDonde[d] = append(porDonde[d], r)
	}
	for _, d := range donde {
		mas(strings.Join(porDonde[d], ", "), d, "", func() error { return probarImagenes(ctx, c, d) })
	}
	var wg sync.WaitGroup
	for i, f := range pruebas {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i].Err = sinDireccion(f())
		}()
	}
	wg.Wait()
	return out
}

func unir(base, resto string) string { return strings.TrimSuffix(base, "/") + "/" + resto }

// sinDireccion leaves an HTTP error's reason only: its address is said apart.
func sinDireccion(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err
	}
	return err
}

// leer is the start of an address's body (up to most bytes), and where it
// was read from after its redirects.
func leer(ctx context.Context, c *http.Client, address string, most int64) ([]byte, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, most))
	return b, resp.Request.URL, err
}

// archivo downloads a package's file and looks at how it starts.
func archivo(ctx context.Context, c *http.Client, address string, empieza []byte) error {
	b, _, err := leer(ctx, c, address, 1<<20)
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(b, empieza) {
		return errors.New(M("what it served is not the package"))
	}
	return nil
}

// probarNPM reads the version and downloads the file it points to.
func probarNPM(ctx context.Context, c *http.Client, base string) error {
	b, _, err := leer(ctx, c, unir(base, paqueteNPM), 1<<20)
	if err != nil {
		return err
	}
	var v struct {
		Dist struct{ Tarball string }
	}
	if err := json.Unmarshal(b, &v); err != nil || v.Dist.Tarball == "" {
		return errors.New(M("what it served is not the package"))
	}
	return archivo(ctx, c, v.Dist.Tarball, esGzip)
}

var enlaceRueda = regexp.MustCompile(`href="([^"#]+\.whl)["#]`)

// probarPIP reads the package's list and downloads the last wheel in it.
func probarPIP(ctx context.Context, c *http.Client, base string) error {
	b, de, err := leer(ctx, c, unir(base, paquetePIP+"/"), 4<<20)
	if err != nil {
		return err
	}
	ruedas := enlaceRueda.FindAllSubmatch(b, -1)
	if len(ruedas) == 0 {
		return errors.New(M("its list of the package is empty"))
	}
	rueda, err := de.Parse(strings.ReplaceAll(string(ruedas[len(ruedas)-1][1]), "&amp;", "&"))
	if err != nil {
		return err
	}
	return archivo(ctx, c, rueda.String(), esZip)
}

// probarImagenes asks an image mirror for the registry API, with TLS or
// without, as it is set up on each node apart.
func probarImagenes(ctx context.Context, c *http.Client, donde string) error {
	direcciones := []string{donde}
	if !strings.Contains(donde, "://") {
		direcciones = []string{"https://" + donde, "http://" + donde}
	}
	var err error
	for _, d := range direcciones {
		var req *http.Request
		if req, err = http.NewRequestWithContext(ctx, http.MethodGet, unir(d, "v2/"), nil); err != nil {
			return err
		}
		var resp *http.Response
		if resp, err = c.Do(req); err != nil {
			continue
		}
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusUnauthorized {
			return nil
		}
		err = fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return err
}

// Plazo is how long the mirrors get to answer: the first time, one fetches
// the package from outside.
const Plazo = 45 * time.Second
