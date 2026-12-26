package tcppc

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestHandleTCPSession(t *testing.T) {
	for name, data := range map[string][]byte{
		"no data": nil,
		"small":   []byte("hello\x00\xff"),
		// Larger than the read buffer.
		"large": bytes.Repeat([]byte("0123456789"), 1000),
	} {
		t.Run(name, func(t *testing.T) {
			w, path := newTestWriter(t)
			client, server := tcpPair(t)
			before := counter.count()
			wait := start(t, func() { HandleTCPSession(server, w, 10) })

			if _, err := client.Write(data); err != nil {
				t.Fatal(err)
			}
			if err := client.Close(); err != nil {
				t.Fatal(err)
			}
			wait()

			session := readSession(t, path)
			checkFlow(t, session.Flow, "tcp", client.LocalAddr(), client.RemoteAddr())
			checkPayloads(t, session.Payloads, data)
			if got := counter.count(); got != before {
				t.Errorf("session counter = %d, want %d", got, before)
			}
		})
	}
}

func TestHandleTCPSessionTimeout(t *testing.T) {
	w, path := newTestWriter(t)
	client, server := tcpPair(t)
	wait := start(t, func() { HandleTCPSession(server, w, 1) })

	if _, err := client.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}

	// The client keeps the connection open, so only the timeout can end it.
	if _, err := client.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Errorf("Read() error = %v, want EOF", err)
	}
	wait()

	checkPayloads(t, readSession(t, path).Payloads, []byte("hello"))
}

func TestHandleTCPSessionWithoutWriter(t *testing.T) {
	client, server := tcpPair(t)
	wait := start(t, func() { HandleTCPSession(server, nil, 10) })

	if _, err := client.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	wait()
}
