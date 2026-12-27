package tcppc

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"syscall"
	"time"
)

func HandleTCPSession(conn *net.TCPConn, writer *RotWriter, timeout int) {
	defer func() { _ = conn.Close() }()
	defer counter.dec()
	counter.inc()

	var src, dst *net.TCPAddr
	src = conn.RemoteAddr().(*net.TCPAddr)
	dst = conn.LocalAddr().(*net.TCPAddr)

	flow := NewTCPFlow(src, dst)
	session := NewSession(flow)

	log.Printf("TCP: Established: %s (#Sessions: %d)\n", session, counter.count())

	var err error

	buf := make([]byte, 4096)

	for {
		if err = conn.SetDeadline(time.Now().Add(time.Duration(timeout) * time.Second)); err != nil {
			log.Printf("Failed to set deadline: %s: %s\n", session, err)
			break
		}

		// Read may return data together with an error, so record the data first.
		length, readErr := conn.Read(buf)
		if length > 0 {
			data := make([]byte, length)
			copy(data, buf[:length])

			session.AddPayload(data)

			log.Printf("TCP: Received: %s: %q (%d bytes)\n", session, buf[:length], length)
		}

		// Clients often reset the connection or leave it open until the timeout,
		// so any read error is a normal end of the session.
		if readErr != nil {
			break
		}
	}

	if writer != nil {
		outputJson, err := json.Marshal(session)
		if err == nil {
			if _, err := writer.Write(outputJson); err != nil {
				log.Printf("Failed to write data: %s: %s\n", session, err)
			} else {
				log.Printf("Wrote data: %s\n", session)
			}
		} else {
			log.Printf("Failed to encode data as json: %s\n", err)
		}
	}

	if err == nil {
		log.Printf("Closed: %s (#Sessions: %d)\n", session, counter.count())
	} else {
		log.Printf("Aborted: %s %s (#Sessions: %d)\n", session, err, counter.count())
	}
}

// listenTCP disables MPTCP, which Go uses for listeners by default, because
// MPTCP sockets do not support IP_RECVORIGDSTADDR.
func listenTCP(addr *net.TCPAddr) (*net.TCPListener, error) {
	var lc net.ListenConfig
	lc.SetMultipathTCP(false)

	ln, err := lc.Listen(context.Background(), "tcp", addr.String())
	if err != nil {
		return nil, err
	}

	return ln.(*net.TCPListener), nil
}

func StartTCPServer(host string, port int, writer *RotWriter, timeout int) {
	log.Printf("Server Mode: TCP\n")
	log.Printf("Listen: %s:%d\n", host, port)

	addr := &net.TCPAddr{
		IP:   net.ParseIP(host),
		Port: port,
	}

	ln, err := listenTCP(addr)
	if err != nil {
		log.Fatalf("Failed to listen TCP socket: %s\n", err)
	}
	defer func() { _ = ln.Close() }()

	file, err := ln.File()
	if err != nil {
		log.Fatalf("Failed to get a file descriptor of the listener: %s\n", err)
	}
	defer func() { _ = file.Close() }()

	fd := int(file.Fd())
	if err := syscall.SetsockoptInt(fd, syscall.SOL_IP, syscall.IP_TRANSPARENT, 1); err != nil {
		log.Fatalf("Failed to set socket option (IP_TRANSPARENT): %s\n", err)
	}
	if err := syscall.SetsockoptInt(fd, syscall.SOL_IP, syscall.IP_RECVORIGDSTADDR, 1); err != nil {
		log.Fatalf("Failed to set socket option (IP_RECVORIGDSTADDR): %s\n", err)
	}

	log.Printf("Start TCP server.\n")

	for {
		conn, err := ln.AcceptTCP()
		if err != nil {
			log.Fatalf("Failed to accept a new connection: %s\n", err)
		}

		go HandleTCPSession(conn, writer, timeout)
	}
}
