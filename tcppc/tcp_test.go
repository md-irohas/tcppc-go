package tcppc

import (
	"bytes"
	"errors"
	"io"
	"net"
	"syscall"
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
			logged := captureLog(t)
			client, server := tcpPair(t)
			before := counter.count()
			wait := start(t, func() { HandleTCPSession(server, w, 10, Limits{}) })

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
			checkEndLog(t, logged(), "Closed: ")
		})
	}
}

func TestHandleTCPSessionReset(t *testing.T) {
	logged := captureLog(t)
	client, server := tcpPair(t)
	wait := start(t, func() { HandleTCPSession(server, nil, 10, Limits{}) })

	// Closing with zero linger sends RST instead of FIN.
	if err := client.SetLinger(0); err != nil {
		t.Fatal(err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	wait()

	checkEndLog(t, logged(), "Closed: ")
}

func TestHandleTCPSessionAborted(t *testing.T) {
	logged := captureLog(t)
	_, server := tcpPair(t)

	// Setting a deadline fails on a closed connection.
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	HandleTCPSession(server, nil, 10, Limits{})

	checkEndLog(t, logged(), "Aborted: ")
}

func TestHandleTCPSessionTimeout(t *testing.T) {
	w, path := newTestWriter(t)
	logged := captureLog(t)
	client, server := tcpPair(t)
	wait := start(t, func() { HandleTCPSession(server, w, 1, Limits{}) })

	if _, err := client.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}

	// The client keeps the connection open, so only the timeout can end it.
	if _, err := client.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Errorf("Read() error = %v, want EOF", err)
	}
	wait()

	checkPayloads(t, readSession(t, path).Payloads, []byte("hello"))
	checkEndLog(t, logged(), "Closed: ")
}

func TestHandleTCPSessionWithoutWriter(t *testing.T) {
	client, server := tcpPair(t)
	wait := start(t, func() { HandleTCPSession(server, nil, 10, Limits{}) })

	if _, err := client.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	wait()
}

func TestListenTCP(t *testing.T) {
	ln, err := listenTCP(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	rawConn, err := ln.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var proto int
	var protoErr error
	err = rawConn.Control(func(fd uintptr) {
		proto, protoErr = syscall.GetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_PROTOCOL)
	})
	if err != nil || protoErr != nil {
		t.Fatal(err, protoErr)
	}

	if proto != syscall.IPPROTO_TCP {
		t.Errorf("got protocol %d, want %d (TCP)", proto, syscall.IPPROTO_TCP)
	}
}

func TestHandleTCPSessionByteLimit(t *testing.T) {
	for _, tt := range []struct {
		name, data, want string
		flags            []string
	}{
		{"below the limit", "012345678", "012345678", nil},
		{"exactly the limit", "0123456789", "0123456789", []string{flagTruncatedBytes}},
		{"over the limit", "0123456789abc", "0123456789", []string{flagTruncatedBytes}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w, path := newTestWriter(t)
			client, server := tcpPair(t)
			// The timeout is longer than the test waits, so the handler returns
			// only if the client closes or the limit is reached.
			wait := start(t, func() { HandleTCPSession(server, w, 60, Limits{MaxBytes: 10}) })

			if _, err := client.Write([]byte(tt.data)); err != nil {
				t.Fatal(err)
			}
			if tt.flags == nil {
				if err := client.Close(); err != nil {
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
