package main

import (
	"context"
	"crypto/tls"
	"log/slog"
	"net/http"
	"os"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/procedencia"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// firmasDe sets up the platform's signing (encargo 117): its key, from a
// Secret of its namespace that the first start makes.
func firmasDe(ctx context.Context, log *slog.Logger, kube client.Client, ns string, insecure bool) *procedencia.Firmante {
	llave, err := procedencia.LlaveDe(ctx, kube, ns)
	if err != nil {
		log.Warn("provenance: no signing key, so images are not signed", "err", err)
		return nil
	}
	return &procedencia.Firmante{Llave: llave, Registro: procedencia.NuevoRegistro(insecure)}
}

// admisionDe is the server of the cluster's admission (encargo 117,
// ADMISION_IMAGENES=avisar or rechazar): the API replicas answer the API
// server on ADMISION_LISTEN (:9443) for the pods of apps' namespaces, and
// keep the ValidatingWebhookConfiguration pointing at the Service
// ADMISION_SERVICE (rendimiento). Off, it removes that configuration and
// serves nothing (nil).
func admisionDe(ctx context.Context, log *slog.Logger, kube client.Client, ns string, p *platform.Platform, st *store.Store, confiables []string) *http.Server {
	modo := procedencia.ModoDe(os.Getenv("ADMISION_IMAGENES"))
	service := env("ADMISION_SERVICE", "rendimiento")
	log = log.With("component", "admission")
	if modo == procedencia.ModoApagado || p.Firmas == nil {
		if err := procedencia.Configurar(ctx, kube, procedencia.ModoApagado, ns, service, nil); err != nil {
			log.Warn("remove the admission webhook", "err", err)
		}
		return nil
	}
	cert, err := procedencia.CertificadoDe(ctx, kube, ns, service)
	if err != nil {
		log.Warn("no certificate for the admission webhook: it is off", "err", err)
		return nil
	}
	pair, err := tls.X509KeyPair(cert.Cert, cert.Llave)
	if err != nil {
		log.Warn("the admission webhook's certificate does not load: it is off", "err", err)
		return nil
	}
	lib := &platform.Liberadas{P: p}
	a := &procedencia.Admision{
		Modo:         modo,
		Revisor:      procedencia.Revisor{Publica: &p.Firmas.Llave.PublicKey, Registro: p.Firmas.Registro},
		RegistroHost: p.Config.Registry,
		Liberadas:    lib.De,
		Confiables:   confiables,
		Log:          log,
		Anotar: func(ctx context.Context, av procedencia.Aviso) {
			if err := st.AnotarAviso(ctx, store.AvisoAdmision{Namespace: av.Namespace, Objeto: av.Objeto, Imagen: av.Imagen, Motivo: av.Motivo, Rechazada: av.Rechazada}); err != nil {
				log.Warn("note what the admission found", "err", err)
			}
		},
	}
	mux := http.NewServeMux()
	mux.Handle("POST "+procedencia.RutaWebhook, a)
	if err := procedencia.Configurar(ctx, kube, modo, ns, service, cert.CA); err != nil {
		log.Warn("keep the admission webhook", "err", err)
	}
	log.Info("admission of images", "mode", modo)
	return &http.Server{
		Addr: env("ADMISION_LISTEN", ":9443"), Handler: mux, ReadHeaderTimeout: 10 * time.Second,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12},
	}
}
