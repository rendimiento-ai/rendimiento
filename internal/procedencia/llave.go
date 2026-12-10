package procedencia

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Secrets of the platform's namespace this package keeps.
const (
	// SecretLlave holds the signing key: key.pem (private, PKCS #8) and
	// cosign.pub (public), for `cosign verify --key`.
	SecretLlave = "rendimiento-firma-imagenes"
	// SecretTLS holds the admission webhook's certificate and its CA.
	SecretTLS = "rendimiento-admision-tls"
)

// secretUnaVez reads a Secret of ns, or makes it with hacer when there is
// none: whichever replica comes first makes it, and the others read it.
func secretUnaVez(ctx context.Context, c client.Client, ns, name string, hacer func() (map[string][]byte, error)) (map[string][]byte, error) {
	var s corev1.Secret
	err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &s)
	if err == nil {
		return s.Data, nil
	}
	if !apierrors.IsNotFound(err) {
		return nil, err
	}
	data, err := hacer()
	if err != nil {
		return nil, err
	}
	s = corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns, Labels: map[string]string{"app.kubernetes.io/managed-by": "rendimiento"}},
		Type:       corev1.SecretTypeOpaque,
		Data:       data,
	}
	if err := c.Create(ctx, &s); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return nil, err
		}
		if err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &s); err != nil {
			return nil, err
		}
	}
	return s.Data, nil
}

// LlaveDe is the platform's signing key, from its Secret in ns; the first
// start makes it.
func LlaveDe(ctx context.Context, c client.Client, ns string) (*ecdsa.PrivateKey, error) {
	data, err := secretUnaVez(ctx, c, ns, SecretLlave, func() (map[string][]byte, error) {
		k, err := NuevaLlave()
		if err != nil {
			return nil, err
		}
		priv, pub, err := PEMs(k)
		if err != nil {
			return nil, err
		}
		return map[string][]byte{"key.pem": priv, "cosign.pub": pub}, nil
	})
	if err != nil {
		return nil, err
	}
	return LeerLlave(data["key.pem"])
}

// Certificado is the webhook's serving certificate and the CA the API
// server checks it with.
type Certificado struct {
	CA, Cert, Llave []byte // PEM
}

// CertificadoDe is the admission webhook's certificate for the Service
// service of ns, from its Secret; the first start makes a CA and a
// certificate signed by it, for ten years.
func CertificadoDe(ctx context.Context, c client.Client, ns, service string) (Certificado, error) {
	data, err := secretUnaVez(ctx, c, ns, SecretTLS, func() (map[string][]byte, error) {
		return nuevoCertificado(service, ns)
	})
	if err != nil {
		return Certificado{}, err
	}
	if len(data["ca.crt"]) == 0 || len(data["tls.crt"]) == 0 || len(data["tls.key"]) == 0 {
		return Certificado{}, fmt.Errorf("secret %s/%s is missing ca.crt, tls.crt or tls.key", ns, SecretTLS)
	}
	return Certificado{CA: data["ca.crt"], Cert: data["tls.crt"], Llave: data["tls.key"]}, nil
}

func nuevoCertificado(service, ns string) (map[string][]byte, error) {
	caKey, err := NuevaLlave()
	if err != nil {
		return nil, err
	}
	ahora := time.Now().Add(-time.Hour)
	hasta := ahora.Add(10 * 365 * 24 * time.Hour)
	caTpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "rendimiento admission CA"},
		NotBefore:             ahora,
		NotAfter:              hasta,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTpl, caTpl, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, err
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		return nil, err
	}
	key, err := NuevaLlave()
	if err != nil {
		return nil, err
	}
	dns := []string{service, service + "." + ns, service + "." + ns + ".svc", service + "." + ns + ".svc.cluster.local"}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: dns[2]},
		DNSNames:     dns,
		NotBefore:    ahora,
		NotAfter:     hasta,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca, &key.PublicKey, caKey)
	if err != nil {
		return nil, err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		"ca.crt":  pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}),
		"tls.crt": pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		"tls.key": pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}),
	}, nil
}
