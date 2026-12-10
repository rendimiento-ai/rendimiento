package paquetes

import (
	"testing"
)

func TestDiferencia(t *testing.T) {
	for _, tc := range []struct {
		file           string
		antes, despues string
		want           []Cambio
	}{
		{"web/package-lock.json",
			`{"lockfileVersion": 3, "packages": {"": {"name": "web"}, "node_modules/react": {"version": "18.3.1"}, "node_modules/a/node_modules/b": {"version": "1.0.0"}, "node_modules/left-pad": {"version": "1.3.0"}}}`,
			`{"lockfileVersion": 3, "packages": {"": {"name": "web"}, "node_modules/react": {"version": "19.0.0"}, "node_modules/scheduler": {"version": "0.25.0"}}}`,
			[]Cambio{{Paquete: "left-pad", Ecosistema: Npm, Antes: "1.3.0", Archivo: "web/package-lock.json"},
				{Paquete: "react", Ecosistema: Npm, Antes: "18.3.1", Despues: "19.0.0", Archivo: "web/package-lock.json"},
				{Paquete: "scheduler", Ecosistema: Npm, Despues: "0.25.0", Archivo: "web/package-lock.json"}}},
		{"requirements.txt", "# app\nPandas==2.2.3\nfastapi>=0.110,<0.120\nsqlalchemy[asyncio]==2.0.36\n-r base.txt\n", "pandas==3.0.0\nfastapi>=0.110,<0.120\nsqlalchemy[asyncio]==2.0.36\n",
			[]Cambio{{Paquete: "pandas", Ecosistema: PyPI, Antes: "==2.2.3", Despues: "==3.0.0", Archivo: "requirements.txt", Directa: true}}},
		{"poetry.lock", "[[package]]\nname = \"Flask\"\nversion = \"3.0.3\"\n\n[package.dependencies]\nclick = \">=8\"\n\n[[package]]\nname = \"click\"\nversion = \"8.1.7\"\n\n[metadata]\nlock-version = \"2.0\"\n",
			"[[package]]\nname = \"Flask\"\nversion = \"3.1.0\"\n\n[[package]]\nname = \"click\"\nversion = \"8.1.7\"\n",
			[]Cambio{{Paquete: "flask", Ecosistema: PyPI, Antes: "3.0.3", Despues: "3.1.0", Archivo: "poetry.lock"}}},
		{"go.mod", "module x\n\ngo 1.25\n\nrequire github.com/a/b v1.2.0\n\nrequire (\n\tgolang.org/x/net v0.30.0 // indirect\n\tgithub.com/c/d v0.1.0\n)\n",
			"module x\n\ngo 1.25\n\nrequire github.com/a/b v1.2.0\n\nrequire (\n\tgolang.org/x/net v0.31.0 // indirect\n\tgithub.com/c/d v0.1.0\n)\n",
			[]Cambio{{Paquete: "golang.org/x/net", Ecosistema: Go, Antes: "v0.30.0", Despues: "v0.31.0", Archivo: "go.mod", Directa: true}}},
		{"Cargo.lock", "[[package]]\nname = \"serde\"\nversion = \"1.0.210\"\nchecksum = \"x\"\n", "[[package]]\nname = \"serde\"\nversion = \"1.0.215\"\nchecksum = \"y\"\n",
			[]Cambio{{Paquete: "serde", Ecosistema: Cargo, Antes: "1.0.210", Despues: "1.0.215", Archivo: "Cargo.lock"}}},
		{"Dockerfile", "FROM python:3.12", "FROM python:3.13", nil},
	} {
		got := Diferencia(tc.file, []byte(tc.antes), []byte(tc.despues))
		if len(got) != len(tc.want) {
			t.Errorf("%s: %+v, want %+v", tc.file, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s [%d]: %+v, want %+v", tc.file, i, got[i], tc.want[i])
			}
		}
	}
}

func TestComparar(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"1.10.0", "1.9.2", 1}, {"v0.30.0", "v0.31.0", -1}, {"==2.2.3", "==3.0.0", -1}, {"^18.3.1", "18.3.1", 0},
		{"3.0.0rc1", "3.0.0", -1}, {"3.0.0", "3.0.0-beta.2", 1}, {">=2,<3", "2", 0}, {"2.1", "2.1.0", 0},
	} {
		if got := Comparar(tc.a, tc.b); got != tc.want {
			t.Errorf("Comparar(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
	if !(Cambio{Antes: "==2.2.3", Despues: "==2.1.0"}).Baja() || (Cambio{Antes: "1", Despues: ""}).Baja() {
		t.Error("Baja")
	}
	for spec, want := range map[string]bool{"==2.2.3": true, "2.2.3": true, "^2.2.3": false, ">=2,<3": false, "==2.*": false, "*": false, "1.x": false, "latest": false} {
		if Exacta(spec) != want {
			t.Errorf("Exacta(%q) = %v", spec, !want)
		}
	}
}

func TestSalto(t *testing.T) {
	for _, c := range []struct{ antes, despues, want string }{
		{"1.26.4", "1.26.5", SaltoParche},
		{"==2.2.3", "==2.3.0", SaltoMenor},
		{"^18.3.1", "^19.0.0", SaltoMayor},
		{"0.110.0", "0.115.0", SaltoMayor}, // below 1.0.0 a minor jump may break
		{"0.110.0", "0.110.2", SaltoParche},
		{"v1.9.2", "v1.10.0", SaltoMenor},
		{"2.2.3", "3.0.0rc1", SaltoMayor}, // a pre-release
		{"1.2.3", "1.2.3", ""},
		{"1.2.4", "1.2.3", ""}, // lowered
		{"", "1.0.0", ""},      // added
	} {
		if got := Salto(c.antes, c.despues); got != c.want {
			t.Errorf("Salto(%q, %q) = %q, want %q", c.antes, c.despues, got, c.want)
		}
	}
	cambios := []Cambio{
		{Paquete: "fastapi", Antes: "==1.2.3", Despues: "==1.2.4", Directa: true},
		{Paquete: "starlette", Antes: "0.40.0", Despues: "0.41.0"}, // a dependency of a dependency
	}
	if got := SaltoDe(cambios); got != SaltoParche {
		t.Errorf("the app's own jump: %q", got)
	}
	if got := SaltoDe(cambios[1:]); got != SaltoMayor {
		t.Errorf("only a lockfile's: %q", got)
	}
	if got := SaltoDe(append(cambios, Cambio{Paquete: "nuevo", Despues: "1.0.0", Directa: true})); got != "" {
		t.Errorf("one added: %q", got)
	}
}
