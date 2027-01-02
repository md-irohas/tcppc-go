package tcppc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"log"
	"net"
	"syscall"
	"unsafe"
)

func getOrigDst(oob []byte, oobn int) (*net.UDPAddr, error) {
	msgs, err := syscall.ParseSocketControlMessage(oob[:oobn])
	if err != nil {
		return nil, err
	}

	var origDst *net.UDPAddr

	for _, msg := range msgs {
		if msg.Header.Level == syscall.SOL_IP && msg.Header.Type == syscall.IP_RECVORIGDSTADDR {
			origDstRaw := &syscall.RawSockaddrInet4{}
			if err := binary.Read(bytes.NewReader(msg.Data), binary.LittleEndian, origDstRaw); err != nil {
				return nil, err
			}

			switch origDstRaw.Family {
			case syscall.AF_INET:
				pp := (*syscall.RawSockaddrInet4)(unsafe.Pointer(origDstRaw))
				p := (*[2]byte)(unsafe.Pointer(&pp.Port))

				origDst = &net.UDPAddr{
					IP:   net.IPv4(pp.Addr[0], pp.Addr[1], pp.Addr[2], pp.Addr[3]),
					Port: int(p[0])<<8 + int(p[1]),
				}

			default:
				return nil, errors.New("unsupported network family")
			}
		}
	}

	// The kernel attaches no IPv4 destination to IPv6 packets, which the
	// server also receives when it listens on the wildcard address.
	if origDst == nil {
		return nil, errors.New("no original destination in the control messages")
	}

	return origDst, nil
}

// HandleUDPSession records a datagram. flags are the message flags returned by
// ReadMsgUDP.
func HandleUDPSession(src, dst *net.UDPAddr, buf []byte, length, flags int, writer *RotWriter) {
	flow := NewUDPFlow(src, dst)
	session := NewSession(flow)

	data := make([]byte, length)
	copy(data, buf[:length])

	// UDP sessions have no limits, so this never fails.
	_, _ = session.AddPayload(data)

	log.Printf("UDP: Received: %s: %q (%d bytes)\n", session, buf[:length], length)

	if flags&syscall.MSG_TRUNC != 0 {
		session.Metadata.Flags = append(session.Metadata.Flags, flagTruncatedBytes)
		log.Printf("UDP: datagram truncated: %s\n", session)
	}

	if writer != nil {
		if err := writer.WriteSession(session); err != nil {
			log.Printf("Failed to write data: %s: %s\n", session, err)
		} else {
			log.Printf("Wrote data: %s\n", session)
		}
	}
}

func StartUDPServer(host string, port int, writer *RotWriter) {
	log.Printf("Server Mode: UDP\n")
	log.Printf("Listen: %s:%d\n", host, port)

	addr := &net.UDPAddr{
		IP:   net.ParseIP(host),
		Port: int(port),
	}

	ln, err := net.ListenUDP("udp", addr)
	if err != nil {
		log.Fatalf("Failed to listen UDP socket: %s\n", err)
	}
	defer func() { _ = ln.Close() }()

	file, err := ln.File()
	if err != nil {
		log.Fatalf("Failed to get a file descriptor of the listener: %s", err)
	}
	defer func() { _ = file.Close() }()

	fd := int(file.Fd())
	if err := syscall.SetsockoptInt(fd, syscall.SOL_IP, syscall.IP_TRANSPARENT, 1); err != nil {
		log.Fatalf("Failed to set socket option (IP_TRANSPARENT): %s\n", err)
	}
	if err := syscall.SetsockoptInt(fd, syscall.SOL_IP, syscall.IP_RECVORIGDSTADDR, 1); err != nil {
		log.Fatalf("Failed to set socket option (IP_RECVORIGDSTADDR): %s\n", err)
	}

	log.Printf("Start UDP server.\n")

	for {
		buf := make([]byte, 2048)
		oob := make([]byte, 1024)

		length, oobn, flags, src, err := ln.ReadMsgUDP(buf, oob)
		if err != nil {
			log.Printf("Failed to read UDP message: %s\n", err)
			continue
		}

		origDst, err := getOrigDst(oob, oobn)
		if err != nil {
			log.Printf("Failed to get the original destination: %s\n", err)
			continue
		}

		go HandleUDPSession(src, origDst, buf, length, flags, writer)
	}
}
