// Command paquete makes a version's signed package (encargo 122): the file
// a cluster without internet imports to update (Environment → Import
// version), or puts in its folder IMPORTAR_DIR.
//
//	go run ./hack/paquete -version 0.3.0 -sha <commit> \
//	    -imagen dist/imagen -deploy deploy -migraciones internal/store/migrations \
//	    -notas dist/NOTAS.md -o dist/rendimiento-0.3.0.paquete
//
//	go run ./hack/paquete -version 0.3.0 -osv dist/osv \
//	    -o dist/rendimiento-0.3.0-osv.paquete
//
// -imagen is an OCI layout (docker buildx build --platform
// linux/amd64,linux/arm64 --output type=oci, unpacked); -osv a folder of
// OSV dumps named <ecosystem>.zip. It signs with FIRMA_VERSIONES, the
// release key the binarios workflow signs SHA256SUMS with.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/importar"
)

func main() {
	version := flag.String("version", "", "the version's name (0.3.0)")
	sha := flag.String("sha", "", "the commit it was built from")
	imagen := flag.String("imagen", "", "the image as an OCI layout (a folder)")
	deploy := flag.String("deploy", "", "the folder of the platform's manifests (deploy/)")
	migraciones := flag.String("migraciones", "", "the folder of the database's migrations")
	notas := flag.String("notas", "", "the version's notes (Markdown)")
	osv := flag.String("osv", "", "a folder of OSV dumps, one <ecosystem>.zip each")
	salida := flag.String("o", "", "the package to write (.paquete)")
	flag.Parse()
	if *version == "" || *salida == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: paquete -version <v> [-sha <commit>] [-imagen <dir>] [-deploy <dir>] [-migraciones <dir>] [-notas <file>] [-osv <dir>] -o <file>")
		os.Exit(2)
	}
	priv := os.Getenv("FIRMA_VERSIONES")
	if priv == "" {
		fail(fmt.Errorf("FIRMA_VERSIONES (the private key) is not set"))
	}
	doc, err := json.MarshalIndent(importar.Version{Version: *version, SHA: *sha, Fecha: time.Now().UTC().Truncate(time.Second)}, "", "  ")
	if err != nil {
		fail(err)
	}
	fuentes := []importar.Fuente{importar.DeBytes(importar.VersionDoc, append(doc, '\n'))}
	if *notas != "" {
		fuentes = append(fuentes, importar.DeArchivo(importar.NotasDoc, *notas))
	}
	carpeta := func(prefijo, dir string, solo func(string) bool) {
		if dir == "" {
			return
		}
		fs, err := importar.DeCarpeta(prefijo, dir)
		if err != nil {
			fail(err)
		}
		for _, f := range fs {
			if solo == nil || solo(f.Nombre) {
				fuentes = append(fuentes, f)
			}
		}
	}
	carpeta("imagen/", *imagen, nil)
	carpeta("deploy/", *deploy, nil)
	carpeta("migraciones/", *migraciones, func(n string) bool { return strings.HasSuffix(n, ".sql") })
	carpeta("osv/", *osv, func(n string) bool { return filepath.Ext(n) == ".zip" && filepath.Dir(n) == "osv" })

	tmp := *salida + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		fail(err)
	}
	if err := importar.Escribir(f, priv, fuentes); err != nil {
		f.Close()
		os.Remove(tmp)
		fail(err)
	}
	if err := f.Close(); err != nil {
		fail(err)
	}
	if err := os.Rename(tmp, *salida); err != nil {
		fail(err)
	}
	info, _ := os.Stat(*salida)
	fmt.Printf("%s: %d files, %d MB, signed\n", *salida, len(fuentes)+2, info.Size()>>20)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "paquete:", err)
	os.Exit(1)
}
