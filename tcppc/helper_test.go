package tcppc

import (
	"bytes"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// testTimeout keeps a broken test from blocking until the go test timeout.
const testTimeout = 10 * time.Second

// newTestWriter opens the file synchronously because NewWriter opens it in a
// goroutine, which would make the tests depend on timing.
func newTestWriter(t *testing.T) (*RotWriter, string) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "session.jsonl")
	w := &RotWriter{FileNameFmt: path, Location: time.UTC}
	w.update()
	t.Cleanup(func() { _ = w.Close() })

	return w, path
}

// readSession expects the file to contain exactly one session.
func readSession(t *testing.T, path string) *Session {
	t.Helper()

	raw := readFile(t, path)
	if n := bytes.Count(raw, []byte("\n")); n != 1 {
		t.Fatalf("got %d lines, want 1: %q", n, raw)
	}

	session := &Session{}
	if err := json.Unmarshal(raw, session); err != nil {
		t.Fatalf("invalid JSON %q: %s", raw, err)
	}
	return session
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// tcpPair returns both ends of a loopback connection.
func tcpPair(t *testing.T) (client, server *net.TCPConn) {
	t.Helper()

	ln, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	client, err = net.DialTCP("tcp", nil, ln.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	server, err = ln.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })

	if err := client.SetDeadline(time.Now().Add(testTimeout)); err != nil {
		t.Fatal(err)
	}
	return client, server
}

// start runs a session handler and returns a function that waits for it.
func start(t *testing.T, handler func()) (wait func()) {
	t.Helper()

	done := make(chan struct{})
	go func() {
		defer close(done)
		handler()
	}()

	return func() {
		t.Helper()
		select {
		case <-done:
		case <-time.After(testTimeout):
			t.Fatal("the session handler did not return")
		}
	}
}

func checkFlow(t *testing.T, got *Flow, proto string, src, dst net.Addr) {
	t.Helper()

	if got == nil {
		t.Fatal("flow is missing")
	}
	gotSrc := (&net.TCPAddr{IP: got.Src, Port: got.Sport}).String()
	gotDst := (&net.TCPAddr{IP: got.Dst, Port: got.Dport}).String()
	if got.Proto != proto || gotSrc != src.String() || gotDst != dst.String() {
		t.Errorf("got flow %s, want %s %s <-> %s", got, proto, src, dst)
	}
}

// checkPayloads compares the concatenated data because a stream may be split
// at any position.
func checkPayloads(t *testing.T, payloads []*Payload, want []byte) {
	t.Helper()

	var got []byte
	for i, p := range payloads {
		if p.Index != uint(i) {
			t.Errorf("payload %d has index %d", i, p.Index)
		}
		got = append(got, p.Data...)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("got %d bytes of payload, want %d bytes with the same content", len(got), len(want))
	}
}
