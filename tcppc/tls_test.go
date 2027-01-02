package tcppc

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"math/big"
	"testing"
	"time"
)

// newTLSConfig generates a certificate so that no private key is stored in the
// repository.
func newTLSConfig(t *testing.T) *tls.Config {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	return &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
	}
}

func TestHandleTLSSession(t *testing.T) {
	w, path := newTestWriter(t)
	logged := captureLog(t)
	client, server := tcpPair(t)
	before := counter.count()
	wait := start(t, func() { HandleTLSSession(tls.Server(server, newTLSConfig(t)), w, 10, Limits{}) })

	// The certificate is self-signed, and its verification is not under test.
	tlsClient := tls.Client(client, &tls.Config{InsecureSkipVerify: true})
	if _, err := tlsClient.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := tlsClient.Close(); err != nil {
		t.Fatal(err)
	}
	wait()

	session := readSession(t, path)
	checkFlow(t, session.Flow, "tls", client.LocalAddr(), client.RemoteAddr())
	checkPayloads(t, session.Payloads, []byte("hello"))
	if got := counter.count(); got != before {
		t.Errorf("session counter = %d, want %d", got, before)
	}
	checkEndLog(t, logged(), "Closed: ")
}

// With TLS 1.2, Read returns the data together with io.EOF if close_notify has
// already arrived.
func TestHandleTLSSessionDataWithEOF(t *testing.T) {
	w, path := newTestWriter(t)
	client, server := tcpPair(t)
	tlsServer := tls.Server(server, newTLSConfig(t))
	tlsClient := tls.Client(client, &tls.Config{InsecureSkipVerify: true, MaxVersion: tls.VersionTLS12})

	waitHandshake := start(t, func() {
		if err := tlsServer.Handshake(); err != nil {
			t.Error(err)
		}
	})
	if err := tlsClient.Handshake(); err != nil {
		t.Fatal(err)
	}
	waitHandshake()

	// Send everything before the handler starts reading.
	if _, err := tlsClient.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := tlsClient.Close(); err != nil {
		t.Fatal(err)
	}
	HandleTLSSession(tlsServer, w, 10, Limits{})

	checkPayloads(t, readSession(t, path).Payloads, []byte("hello"))
}

func TestHandleTLSSessionHandshakeFailure(t *testing.T) {
	w, path := newTestWriter(t)
	logged := captureLog(t)
	client, server := tcpPair(t)
	wait := start(t, func() { HandleTLSSession(tls.Server(server, newTLSConfig(t)), w, 10, Limits{}) })

	if _, err := client.Write([]byte("GET / HTTP/1.1\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	wait()

	session := readSession(t, path)
	checkFlow(t, session.Flow, "tls", client.LocalAddr(), client.RemoteAddr())
	checkPayloads(t, session.Payloads, nil)
	checkEndLog(t, logged(), "Closed: ")
}

func TestHandleTLSSessionAborted(t *testing.T) {
	logged := captureLog(t)
	_, server := tcpPair(t)

	// Setting a deadline fails on a closed connection.
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	HandleTLSSession(tls.Server(server, newTLSConfig(t)), nil, 10, Limits{})

	checkEndLog(t, logged(), "Aborted: ")
}

func TestHandleTLSSessionTimeout(t *testing.T) {
	w, path := newTestWriter(t)
	logged := captureLog(t)
	client, server := tcpPair(t)
	wait := start(t, func() { HandleTLSSession(tls.Server(server, newTLSConfig(t)), w, 1, Limits{}) })

	// The client never starts the handshake, so only the timeout can end it.
	if _, err := client.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Errorf("Read() error = %v, want EOF", err)
	}
	wait()

	checkPayloads(t, readSession(t, path).Payloads, nil)
	checkEndLog(t, logged(), "Closed: ")
}

// TLS is used because each record is returned by its own Read, while TCP may
// combine the writes into one payload.
func TestHandleTLSSessionPayloadLimit(t *testing.T) {
	for _, tt := range []struct {
		name   string
		writes []string
		want   string
		flags  []string
	}{
		{"below the limit", []string{"a"}, "a", nil},
		{"exactly the limit", []string{"a", "b"}, "ab", []string{flagTruncatedPayloads}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w, path := newTestWriter(t)
			client, server := tcpPair(t)
			config := newTLSConfig(t)
			// Unread session tickets would reset the connection on close.
			config.SessionTicketsDisabled = true
			wait := start(t, func() {
				HandleTLSSession(tls.Server(server, config), w, 60, Limits{MaxPayloads: 2})
			})

			tlsClient := tls.Client(client, &tls.Config{InsecureSkipVerify: true})
			for _, data := range tt.writes {
				if _, err := tlsClient.Write([]byte(data)); err != nil {
					t.Fatal(err)
				}
			}
			if tt.flags == nil {
				if err := tlsClient.Close(); err != nil {
					t.Fatal(err)
				}
			}
			wait()

			session := readSession(t, path)
			checkPayloads(t, session.Payloads, []byte(tt.want))
			checkFlags(t, session, tt.flags...)
		})
	}
}
