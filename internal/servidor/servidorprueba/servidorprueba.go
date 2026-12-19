// Package servidorprueba is an SSH server for tests: it signs in one key,
// runs each command with a function of the test's, forwards connections to
// this machine (its 127.0.0.1 is the "server's") and opens ports to find a
// free one, as an OpenSSH server does.
package servidorprueba

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
)

// Comando runs one command (as the client sent it, quoted) and returns its
// exit status.
type Comando func(cmd string, out io.Writer) int

// Servidor is a running test server.
type Servidor struct {
	Host   string
	Puerto int
	// Huella is its host key's fingerprint.
	Huella string

	ln        net.Listener
	signer    ssh.Signer
	mu        sync.Mutex
	permitida ssh.PublicKey
	comando   Comando
	// Comandos are the commands it ran, in order.
	Comandos []string
}

// Nuevo starts a server with a new host key on 127.0.0.1; it stops with the test.
func Nuevo(t testing.TB, comando Comando) *Servidor {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return NuevoCon(t, signer, comando)
}

// NuevoCon starts a server with the host key given.
func NuevoCon(t testing.TB, hostKey ssh.Signer, comando Comando) *Servidor {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &Servidor{ln: ln, signer: hostKey, comando: comando, Host: "127.0.0.1", Puerto: ln.Addr().(*net.TCPAddr).Port,
		Huella: ssh.FingerprintSHA256(hostKey.PublicKey())}
	t.Cleanup(func() { ln.Close() })
	go s.servir()
	return s
}

// Permitir lets the key in (an authorized_keys line).
func (s *Servidor) Permitir(t testing.TB, authorized string) {
	t.Helper()
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(authorized))
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.permitida = k
	s.mu.Unlock()
}

// Ejecutados are the commands it ran so far.
func (s *Servidor) Ejecutados() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.Comandos...)
}

func (s *Servidor) servir() {
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.permitida != nil && string(s.permitida.Marshal()) == string(key.Marshal()) {
			return &ssh.Permissions{}, nil
		}
		return nil, io.EOF
	}}
	cfg.AddHostKey(s.signer)
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.conexion(c, cfg)
	}
}

func (s *Servidor) conexion(c net.Conn, cfg *ssh.ServerConfig) {
	sc, chans, reqs, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		c.Close()
		return
	}
	defer sc.Close()
	go s.globales(reqs)
	for nc := range chans {
		switch nc.ChannelType() {
		case "session":
			go s.sesion(nc)
		case "direct-tcpip":
			go reenviar(nc)
		default:
			_ = nc.Reject(ssh.UnknownChannelType, "no")
		}
	}
}

// globales answers tcpip-forward (with a real port of this machine, closed
// at once) and keepalives.
func (s *Servidor) globales(reqs <-chan *ssh.Request) {
	for r := range reqs {
		switch r.Type {
		case "tcpip-forward":
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				_ = r.Reply(false, nil)
				continue
			}
			port := ln.Addr().(*net.TCPAddr).Port
			ln.Close()
			b := make([]byte, 4)
			binary.BigEndian.PutUint32(b, uint32(port))
			_ = r.Reply(true, b)
		case "cancel-tcpip-forward":
			_ = r.Reply(true, nil)
		default:
			if r.WantReply {
				_ = r.Reply(false, nil)
			}
		}
	}
}

func (s *Servidor) sesion(nc ssh.NewChannel) {
	ch, reqs, err := nc.Accept()
	if err != nil {
		return
	}
	defer ch.Close()
	for r := range reqs {
		if r.Type != "exec" {
			if r.WantReply {
				_ = r.Reply(false, nil)
			}
			continue
		}
		var p struct{ Cmd string }
		_ = ssh.Unmarshal(r.Payload, &p)
		_ = r.Reply(true, nil)
		s.mu.Lock()
		s.Comandos = append(s.Comandos, p.Cmd)
		s.mu.Unlock()
		code := 127
		if s.comando != nil {
			code = s.comando(p.Cmd, ch)
		}
		_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{uint32(code)}))
		return
	}
}

func reenviar(nc ssh.NewChannel) {
	var p struct {
		Host       string
		Port       uint32
		OriginHost string
		OriginPort uint32
	}
	if err := ssh.Unmarshal(nc.ExtraData(), &p); err != nil {
		_ = nc.Reject(ssh.ConnectionFailed, "bad request")
		return
	}
	c, err := net.Dial("tcp", net.JoinHostPort(p.Host, strconv.Itoa(int(p.Port))))
	if err != nil {
		_ = nc.Reject(ssh.ConnectionFailed, err.Error())
		return
	}
	ch, reqs, err := nc.Accept()
	if err != nil {
		c.Close()
		return
	}
	go ssh.DiscardRequests(reqs)
	go func() { _, _ = io.Copy(ch, c); _ = ch.CloseWrite() }()
	_, _ = io.Copy(c, ch)
	c.Close()
	ch.Close()
}
