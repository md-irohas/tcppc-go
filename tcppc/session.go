package tcppc

import (
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/jehiah/go-strftime"
)

const (
	TIME_FMT = "%Y-%m-%dT%H:%M:%S%z"
)

// formatVersion is the version of the session data format. Records without
// "_tcppc" are version 1. Raise it when keys or their meanings change after a
// release. Adding a flag does not require it.
const formatVersion = 2

// Flags of the session data. Both mean that a TCP/TLS session was closed because
// it reached a limit, so the record may not have all the data the peer sent.
// flagTruncatedBytes also means that a UDP datagram exceeded the receive buffer.
const (
	flagTruncatedBytes    = "truncated_bytes"
	flagTruncatedPayloads = "truncated_payloads"
)

func formatTimeStr(t *time.Time) string {
	return strftime.Format(TIME_FMT, *t)
}

type Flow struct {
	Proto string `json:"proto"`
	Src   net.IP `json:"src"`
	Sport int    `json:"sport"`
	Dst   net.IP `json:"dst"`
	Dport int    `json:"dport"`
}

func NewTCPFlow(src, dst *net.TCPAddr) *Flow {
	return &Flow{"tcp", src.IP, src.Port, dst.IP, dst.Port}
}

func NewTLSFlow(src, dst *net.TCPAddr) *Flow {
	return &Flow{"tls", src.IP, src.Port, dst.IP, dst.Port}
}

func NewUDPFlow(src, dst *net.UDPAddr) *Flow {
	return &Flow{"udp", src.IP, src.Port, dst.IP, dst.Port}
}

func (f *Flow) String() string {
	return fmt.Sprintf("Flow: %s %s:%d <-> %s:%d", f.Proto, f.Src.String(), f.Sport, f.Dst.String(), f.Dport)
}

type Payload struct {
	Index     uint      `json:"index"`
	Timestamp time.Time `json:"timestamp"`
	Data      []byte    `json:"data"`
}

func NewPayload(index uint, timestamp time.Time, data []byte) *Payload {
	return &Payload{index, timestamp, data}
}

func (p *Payload) String() string {
	return fmt.Sprintf("Payload %d: %s: %v", p.Index, formatTimeStr(&p.Timestamp), p.Data)
}

// Metadata is the information about the record itself.
type Metadata struct {
	Version int      `json:"version"`
	Flags   []string `json:"flags,omitempty"`
}

var errLimitReached = errors.New("session limit reached")

// Limits restricts the data recorded in a TCP/TLS session. Zero means no limit.
type Limits struct {
	MaxBytes    int
	MaxPayloads int
}

type Session struct {
	Metadata  Metadata   `json:"_tcppc"`
	Timestamp time.Time  `json:"timestamp"`
	Flow      *Flow      `json:"flow"`
	Payloads  []*Payload `json:"payloads"`

	limits Limits
	size   int // Total bytes of the payloads.
}

func NewSession(flow *Flow) *Session {
	return &Session{Metadata: Metadata{Version: formatVersion}, Timestamp: time.Now(), Flow: flow}
}

func (s *Session) String() string {
	return fmt.Sprintf("Session: %s: %s (%d payloads)", formatTimeStr(&s.Timestamp), s.Flow, len(s.Payloads))
}

// AddPayload adds the data up to the limits. It returns errLimitReached if the
// session has reached a limit, and then the session must be closed.
func (s *Session) AddPayload(data []byte) (*Payload, error) {
	maxBytes, maxPayloads := s.limits.MaxBytes, s.limits.MaxPayloads

	if maxBytes > 0 {
		data = data[:min(len(data), maxBytes-s.size)]
	}

	index := uint(len(s.Payloads))
	ts := time.Now()

	payload := NewPayload(index, ts, data)
	s.Payloads = append(s.Payloads, payload)
	s.size += len(data)

	if maxBytes > 0 && s.size >= maxBytes {
		s.Metadata.Flags = append(s.Metadata.Flags, flagTruncatedBytes)
	}
	if maxPayloads > 0 && len(s.Payloads) >= maxPayloads {
		s.Metadata.Flags = append(s.Metadata.Flags, flagTruncatedPayloads)
	}
	if len(s.Metadata.Flags) > 0 {
		return payload, errLimitReached
	}
	return payload, nil
}
