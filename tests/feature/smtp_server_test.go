package feature_test

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// smtpServer is a small SMTP server on 127.0.0.1 that records what it receives.
type smtpServer struct {
	listener net.Listener
	tls      *tls.Config
	// implicitTLS speaks TLS from the first byte, as on port 465.
	implicitTLS bool
	startTLS    bool
	password    string
	reject      string

	mu       sync.Mutex
	logins   []string
	from     string
	rcpts    []string
	data     string
	secured  bool
	messages int
}

func newSMTPServer(t *testing.T, configure func(*smtpServer)) *smtpServer {
	t.Helper()
	s := &smtpServer{password: "secret"}
	if configure != nil {
		configure(s)
	}
	if s.tls == nil && (s.startTLS || s.implicitTLS) {
		s.tls = &tls.Config{Certificates: []tls.Certificate{selfSigned(t)}}
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if s.implicitTLS {
		listener = tls.NewListener(listener, s.tls)
	}
	s.listener = listener
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()

	return s
}

func (s *smtpServer) port() int {
	return s.listener.Addr().(*net.TCPAddr).Port
}

func (s *smtpServer) roots() *x509.CertPool {
	pool := x509.NewCertPool()
	cert, _ := x509.ParseCertificate(s.tls.Certificates[0].Certificate[0])
	pool.AddCert(cert)

	return pool
}

func (s *smtpServer) serve(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(conn)
	reply := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
	secured := s.implicitTLS

	reply("220 fake ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		verb, arg, _ := strings.Cut(line, " ")
		switch strings.ToUpper(verb) {
		case "EHLO":
			reply("250-fake")
			if s.startTLS && !secured {
				reply("250-STARTTLS")
			}
			reply("250 AUTH PLAIN LOGIN")
		case "STARTTLS":
			reply("220 go ahead")
			tlsConn := tls.Server(conn, s.tls)
			if err := tlsConn.Handshake(); err != nil {
				return
			}
			conn, r, secured = tlsConn, bufio.NewReader(tlsConn), true
		case "AUTH":
			mechanism, initial, _ := strings.Cut(arg, " ")
			decoded, _ := base64.StdEncoding.DecodeString(initial)
			parts := strings.Split(string(decoded), "\x00")
			if strings.ToUpper(mechanism) != "PLAIN" || len(parts) != 3 || parts[2] != s.password {
				reply("535 5.7.8 bad credentials")
				continue
			}
			s.mu.Lock()
			s.logins = append(s.logins, parts[1])
			s.mu.Unlock()
			reply("235 ok")
		case "MAIL":
			s.mu.Lock()
			s.from, s.rcpts, s.secured = strings.Trim(strings.TrimPrefix(arg, "FROM:"), "<>"), nil, secured
			s.mu.Unlock()
			reply("250 ok")
		case "RCPT":
			to := strings.Trim(strings.TrimPrefix(arg, "TO:"), "<>")
			if to == s.reject {
				reply("550 5.1.1 no such user")
				continue
			}
			s.mu.Lock()
			s.rcpts = append(s.rcpts, to)
			s.mu.Unlock()
			reply("250 ok")
		case "DATA":
			reply("354 go ahead")
			var data strings.Builder
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if line == ".\r\n" {
					break
				}
				data.WriteString(line)
			}
			s.mu.Lock()
			s.data = data.String()
			s.messages++
			s.mu.Unlock()
			reply("250 queued")
		case "QUIT":
			reply("221 bye")
			return
		default:
			reply("250 ok")
		}
	}
}

func (s *smtpServer) snapshot() smtpServer {
	s.mu.Lock()
	defer s.mu.Unlock()

	return smtpServer{logins: s.logins, from: s.from, rcpts: s.rcpts, data: s.data, secured: s.secured, messages: s.messages}
}

func selfSigned(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func portString(s *smtpServer) string { return strconv.Itoa(s.port()) }
