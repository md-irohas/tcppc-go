//go:build e2e

// End-to-end tests which send traffic to the built tcppc-go binary through TPROXY.
//
// The binary, the network namespace and the iptables rules are prepared outside
// of this test (see test-e2e in the Makefile).

package main_test

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/md-irohas/tcppc-go/tcppc"
)

const (
	timeout      = 10 * time.Second
	pollInterval = 10 * time.Millisecond

	// The iptables rules in the Makefile redirect all ports of proxiedIP to
	// listenPort. Only listenPort is open, so the other ports are reachable only
	// through TPROXY.
	proxiedIP  = "127.0.0.2"
	listenPort = 12345
)

// ports includes both ends of the range and a pair whose bytes are swapped
// (0x0102 and 0x0201) to detect byte order mistakes.
var ports = []int{1, 80, 0x0102, 0x0201, listenPort, 65535}

type process struct {
	cmd  *exec.Cmd
	done chan struct{} // closed when the process has exited
	err  error         // result of the process, valid after done is closed
}

// startTcppc starts tcppc-go and waits until both servers are ready.
func startTcppc(t *testing.T, args ...string) *process {
	t.Helper()

	bin := os.Getenv("TCPPC_E2E_BIN")
	if bin == "" {
		t.Fatal("TCPPC_E2E_BIN is not set. Run 'make test-e2e'.")
	}

	cmd := exec.Command(bin, append([]string{"-p", strconv.Itoa(listenPort)}, args...)...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	p := &process{cmd: cmd, done: make(chan struct{})}
	ready := make(chan struct{})

	go func() {
		defer close(p.done)

		servers := 0
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			line := scanner.Text()
			t.Log(line)

			// "Start TCP server.", "Start TLS server." or "Start UDP server."
			if strings.Contains(line, " Start ") && strings.HasSuffix(line, " server.") {
				if servers++; servers == 2 {
					close(ready)
				}
			}
		}
		// Wait must be called after all reads from the pipe have completed.
		p.err = cmd.Wait()
	}()

	t.Cleanup(func() {
		// Kill fails if the process has already exited, which is expected.
		_ = cmd.Process.Kill()
		<-p.done
	})

	select {
	case <-ready:
	case <-p.done:
		t.Fatalf("tcppc-go exited before the servers started: %v", p.err)
	case <-time.After(timeout):
		t.Fatal("timed out waiting for the servers to start")
	}

	return p
}

// stop sends SIGINT to tcppc-go and checks that it exits cleanly.
func (p *process) stop(t *testing.T) {
	t.Helper()

	if err := p.cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatalf("failed to send SIGINT: %v", err)
	}

	select {
	case <-p.done:
	case <-time.After(timeout):
		t.Fatal("tcppc-go did not exit on SIGINT")
	}

	// The exit status is also non-zero when the race detector finds a race.
	if p.err != nil {
		t.Errorf("tcppc-go did not exit cleanly: %v", p.err)
	}
}

// writeCertificate generates a self-signed certificate so that no private key is
// stored in the repository.
func writeCertificate(t *testing.T) (certFile, keyFile string) {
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
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	certFile, keyFile = filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key")
	for filename, block := range map[string]*pem.Block{
		certFile: {Type: "CERTIFICATE", Bytes: certDER},
		keyFile:  {Type: "PRIVATE KEY", Bytes: keyDER},
	} {
		if err := os.WriteFile(filename, pem.EncodeToMemory(block), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return certFile, keyFile
}

func dial(proto, addr string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: timeout}
	if proto == "tls" {
		// The certificate is self-signed, and its verification is not under test.
		return tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{InsecureSkipVerify: true})
	}
	return dialer.Dial(proto, addr)
}

// sendToPorts sends a unique payload to each port and returns the expected flow
// for each payload.
func sendToPorts(t *testing.T, proto string) map[string]string {
	t.Helper()

	// Keep all connections open at the same time so that mixed-up sessions are
	// detected.
	conns := make(map[int]net.Conn)
	for _, port := range ports {
		conn, err := dial(proto, net.JoinHostPort(proxiedIP, strconv.Itoa(port)))
		if err != nil {
			t.Fatalf("failed to connect to port %d: %v", port, err)
		}
		defer func() { _ = conn.Close() }()
		conns[port] = conn
	}

	flows := make(map[string]string)
	for port, conn := range conns {
		payload := fmt.Sprintf("%s-%d", proto, port)
		if _, err := conn.Write([]byte(payload)); err != nil {
			t.Fatalf("failed to send data to port %d: %v", port, err)
		}
		flows[payload] = fmt.Sprintf("%s %s -> %s:%d", proto, conn.LocalAddr(), proxiedIP, port)
	}
	return flows
}

// waitForSessions waits until the file has n sessions. It does not fail on
// timeout because checkSessions reports which sessions are missing.
func waitForSessions(t *testing.T, filename string, n int) {
	t.Helper()

	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(pollInterval) {
		raw, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Count(raw, []byte("\n")) >= n {
			return
		}
	}
	t.Errorf("timed out waiting for %d sessions", n)
}

// checkSessions compares the flows in the file with want, which maps payloads to
// flows.
func checkSessions(t *testing.T, filename string, want map[string]string) {
	t.Helper()

	raw, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}

	got := make(map[string]string)
	for line := range bytes.Lines(raw) {
		var session tcppc.Session
		if err := json.Unmarshal(line, &session); err != nil {
			t.Fatalf("invalid session %q: %v", line, err)
		}

		var payload []byte
		for _, p := range session.Payloads {
			payload = append(payload, p.Data...)
		}
		f := session.Flow
		flow := fmt.Sprintf("%s %s:%d -> %s:%d", f.Proto, f.Src, f.Sport, f.Dst, f.Dport)

		if _, ok := want[string(payload)]; !ok {
			t.Errorf("unexpected session: %s: %q", flow, payload)
		}
		if _, ok := got[string(payload)]; ok {
			t.Errorf("duplicate session: %s: %q", flow, payload)
		}
		got[string(payload)] = flow
	}

	for payload, flow := range want {
		if got[payload] != flow {
			t.Errorf("flow of %q: got %q, want %q", payload, got[payload], flow)
		}
	}
}

// TestTPROXY checks that the original destination ports are recorded instead of
// the port tcppc-go listens on.
func TestTPROXY(t *testing.T) {
	for _, proto := range []string{"tcp", "tls", "udp"} {
		t.Run(proto, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "session.jsonl")
			args := []string{"-w", filename}
			if proto == "tls" {
				certFile, keyFile := writeCertificate(t)
				args = append(args, "-C", certFile, "-K", keyFile)
			}

			p := startTcppc(t, args...)
			want := sendToPorts(t, proto)
			waitForSessions(t, filename, len(want))
			p.stop(t)

			checkSessions(t, filename, want)
		})
	}
}
