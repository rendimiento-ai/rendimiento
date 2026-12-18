package destino

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/motor"
)

// Suelto is a container on this computer of no project: rendimiento did
// not make it, or made it for an app that is gone.
type Suelto struct {
	Nombre    string `json:"nombre"`
	Imagen    string `json:"imagen"`
	Corriendo bool   `json:"corriendo"`
	Estado    string `json:"estado,omitempty"`
	// De is the app it was made for, when that app is gone.
	De string `json:"de,omitempty"`
}

// ErrDeProyecto: the container belongs to a project; it goes with it.
var ErrDeProyecto = errors.New("the container belongs to a project: remove it from the project instead")

// deRendimientoLocal says whether rendimiento made a container (any of its
// labels) and, when it was for an app, which one.
func deRendimientoLocal(et map[string]string) (bool, string) {
	if a := et[etApp]; a != "" {
		return true, a
	}
	for k := range et {
		if strings.HasPrefix(k, "rendimiento.ai/") {
			return true, ""
		}
	}
	return false, ""
}

// suelto says whether the container is of no project: existe tells
// whether an app (or one of its environments) still exists.
func suelto(info motor.Info, existe func(app string) bool) (Suelto, bool) {
	nuestro, app := deRendimientoLocal(info.Etiquetas)
	s := Suelto{Nombre: info.Nombre, Imagen: info.Imagen, Corriendo: info.Corriendo, Estado: info.Estado}
	switch {
	case !nuestro:
		return s, true
	case app != "" && existe != nil && !existe(app):
		s.De = app
		return s, true
	}
	return s, false
}

// Sueltos are this computer's containers of no project, and how many
// rendimiento made for its apps.
func (l *Local) Sueltos(ctx context.Context, existe func(app string) bool) ([]Suelto, int, error) {
	if l.Motor == nil {
		return nil, 0, ErrSinMirar
	}
	nombres, err := l.Motor.Todos(ctx)
	if err != nil {
		return nil, 0, err
	}
	var out []Suelto
	nuestros := 0
	for _, n := range nombres {
		info, err := l.Motor.Inspeccionar(ctx, n)
		if err != nil {
			continue // it went while we looked
		}
		if s, ok := suelto(info, existe); ok {
			out = append(out, s)
		} else {
			nuestros++
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nombre < out[j].Nombre })
	return out, nuestros, nil
}

// FormaSuelto is how a container of no project was made, to adopt it.
func (l *Local) FormaSuelto(ctx context.Context, nombre string, existe func(app string) bool) (motor.Forma, error) {
	if err := l.esSuelto(ctx, nombre, existe); err != nil {
		return motor.Forma{}, err
	}
	return l.Motor.FormaDe(ctx, nombre)
}

// QuitarSuelto removes a container of no project, and its anonymous
// volumes. One that belongs to a project is refused: it goes with the
// project. The caller has asked a person to confirm.
func (l *Local) QuitarSuelto(ctx context.Context, nombre string, existe func(app string) bool) error {
	if err := l.esSuelto(ctx, nombre, existe); err != nil {
		return err
	}
	return l.Motor.Quitar(ctx, nombre)
}

func (l *Local) esSuelto(ctx context.Context, nombre string, existe func(app string) bool) error {
	if l.Motor == nil {
		return ErrSinMirar
	}
	info, err := l.Motor.Inspeccionar(ctx, nombre)
	if err != nil {
		return err
	}
	if _, ok := suelto(info, existe); !ok {
		return ErrDeProyecto
	}
	return nil
}
