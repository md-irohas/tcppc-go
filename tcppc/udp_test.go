package tcppc

import (
	"bytes"
	"encoding/binary"
	"net"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// newOrigDstMessage builds the control message that the kernel attaches to a
// packet when IP_RECVORIGDSTADDR is enabled.
func newOrigDstMessage(data []byte) []byte {
	msg := make([]byte, syscall.CmsgSpace(len(data)))
	header := (*syscall.Cmsghdr)(unsafe.Pointer(&msg[0]))
	header.Level = syscall.SOL_IP
	header.Type = syscall.IP_RECVORIGDSTADDR
	header.SetLen(syscall.CmsgLen(len(data)))
	copy(msg[syscall.CmsgLen(0):], data)
	return msg
}

func newSockaddr(family uint16, ip net.IP, port uint16) []byte {
	addr := make([]byte, syscall.SizeofSockaddrInet4)
	binary.LittleEndian.PutUint16(addr, family)
	binary.BigEndian.PutUint16(addr[2:], port)
	copy(addr[4:], ip.To4())
	return addr
}

func TestGetOrigDst(t *testing.T) {
	want := &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 0x1234}
	msg := newOrigDstMessage(newSockaddr(syscall.AF_INET, want.IP, uint16(want.Port)))

	// The buffer is larger than the message, as in StartUDPServer.
	oob := make([]byte, 1024)
	oobn := copy(oob, msg)

	got, err := getOrigDst(oob, oobn)
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != want.String() {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestGetOrigDstError(t *testing.T) {
	valid := newSockaddr(syscall.AF_INET, net.IPv4(192, 0, 2, 1), 53)

	invalidLength := newOrigDstMessage(valid)
	(*syscall.Cmsghdr)(unsafe.Pointer(&invalidLength[0])).SetLen(len(invalidLength) + 1)

	otherMessage := newOrigDstMessage(valid)
	(*syscall.Cmsghdr)(unsafe.Pointer(&otherMessage[0])).Type = syscall.IP_PKTINFO

	for name, oob := range map[string][]byte{
		"no message":             nil,
		"other message":          otherMessage,
		"invalid message length": invalidLength,
		"truncated address":      newOrigDstMessage(valid[:4]),
		"unsupported family":     newOrigDstMessage(newSockaddr(syscall.AF_INET6, net.IPv4zero, 53)),
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := getOrigDst(oob, len(oob)); err == nil {
				t.Errorf("got %v, want an error", got)
			}
		})
	}
}

// This checks the parser against a message from the kernel. Unlike
// IP_TRANSPARENT, IP_RECVORIGDSTADDR requires no privileges.
func TestGetOrigDstFromSocket(t *testing.T) {
	server, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Close() }()

	rawConn, err := server.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var sockErr error
	err = rawConn.Control(func(fd uintptr) {
		sockErr = syscall.SetsockoptInt(int(fd), syscall.SOL_IP, syscall.IP_RECVORIGDSTADDR, 1)
	})
	if err != nil || sockErr != nil {
		t.Fatal(err, sockErr)
	}

	client, err := net.DialUDP("udp", nil, server.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	if _, err := client.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}

	if err := server.SetDeadline(time.Now().Add(testTimeout)); err != nil {
		t.Fatal(err)
	}
	oob := make([]byte, 1024)
	_, oobn, _, _, err := server.ReadMsgUDP(make([]byte, 2048), oob)
	if err != nil {
		t.Fatal(err)
	}

	got, err := getOrigDst(oob, oobn)
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != server.LocalAddr().String() {
		t.Errorf("got %s, want %s", got, server.LocalAddr())
	}
}

func TestHandleUDPSession(t *testing.T) {
	w, path := newTestWriter(t)
	src := &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 1000}
	dst := &net.UDPAddr{IP: net.IPv4(198, 51, 100, 2), Port: 53}

	// Only the first length bytes of the buffer belong to the packet.
	HandleUDPSession(src, dst, []byte("hello-garbage"), 5, 0, w)

	session := readSession(t, path)
	checkFlow(t, session.Flow, "udp", src, dst)
	checkPayloads(t, session.Payloads, []byte("hello"))
	if len(session.Payloads) != 1 {
		t.Errorf("got %d payloads, want 1", len(session.Payloads))
	}
}

// The flags come from the kernel, so a real socket is used.
func TestHandleUDPSessionTruncated(t *testing.T) {
	const bufSize = 2048

	for _, tt := range []struct {
		name  string
		size  int
		flags []string
	}{
		{"same size as the buffer", bufSize, nil},
		{"larger than the buffer", bufSize + 1, []string{flagTruncatedBytes}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w, path := newTestWriter(t)
			server, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = server.Close() }()
			dst := server.LocalAddr().(*net.UDPAddr)

			client, err := net.DialUDP("udp", nil, dst)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = client.Close() }()

			data := bytes.Repeat([]byte("a"), tt.size)
			if _, err := client.Write(data); err != nil {
				t.Fatal(err)
			}

			if err := server.SetDeadline(time.Now().Add(testTimeout)); err != nil {
				t.Fatal(err)
			}
			buf := make([]byte, bufSize)
			length, _, flags, src, err := server.ReadMsgUDP(buf, nil)
			if err != nil {
				t.Fatal(err)
			}
			HandleUDPSession(src, dst, buf, length, flags, w)

			session := readSession(t, path)
			checkPayloads(t, session.Payloads, data[:bufSize])
			checkFlags(t, session, tt.flags...)
		})
	}
}

func TestHandleUDPSessionWithoutWriter(t *testing.T) {
	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 53}
	HandleUDPSession(addr, addr, []byte("hello"), 5, 0, nil)
}
