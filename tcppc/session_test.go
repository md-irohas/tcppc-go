package tcppc

import (
	"encoding/json"
	"net"
	"testing"
	"time"
)

func TestNewFlow(t *testing.T) {
	srcIP, dstIP := net.IPv4(192, 0, 2, 1), net.IPv4(198, 51, 100, 2)
	tcpSrc, tcpDst := &net.TCPAddr{IP: srcIP, Port: 1000}, &net.TCPAddr{IP: dstIP, Port: 80}
	udpSrc, udpDst := &net.UDPAddr{IP: srcIP, Port: 1000}, &net.UDPAddr{IP: dstIP, Port: 80}

	checkFlow(t, NewTCPFlow(tcpSrc, tcpDst), "tcp", tcpSrc, tcpDst)
	checkFlow(t, NewTLSFlow(tcpSrc, tcpDst), "tls", tcpSrc, tcpDst)
	checkFlow(t, NewUDPFlow(udpSrc, udpDst), "udp", udpSrc, udpDst)
}

func TestSessionAddPayload(t *testing.T) {
	session := NewSession(&Flow{})

	for i, data := range []string{"first", "second"} {
		p, err := session.AddPayload([]byte(data))
		if err != nil {
			t.Fatal(err)
		}

		if p.Index != uint(i) || string(p.Data) != data {
			t.Errorf("got payload %d %q, want %d %q", p.Index, p.Data, i, data)
		}
		if p.Timestamp.Before(session.Timestamp) {
			t.Errorf("payload %d is older than the session", i)
		}
		if len(session.Payloads) != i+1 || session.Payloads[i] != p {
			t.Errorf("payload %d was not appended to the session", i)
		}
	}
}

func TestSessionAddPayloadLimits(t *testing.T) {
	limits := Limits{MaxBytes: 5, MaxPayloads: 2}

	// Only the last payload reaches the limits.
	for _, tt := range []struct {
		name   string
		limits Limits
		data   []string
		want   string
		flags  []string
	}{
		{"below the limits", limits, []string{"0123"}, "0123", nil},
		{"exactly the byte limit", limits, []string{"01234"}, "01234", []string{flagTruncatedBytes}},
		{"over the byte limit", limits, []string{"0123456"}, "01234", []string{flagTruncatedBytes}},
		{"payload limit", limits, []string{"0", "1"}, "01", []string{flagTruncatedPayloads}},
		{"both limits", limits, []string{"012", "3456"}, "01234", []string{flagTruncatedBytes, flagTruncatedPayloads}},
		{"no limits", Limits{}, []string{"0123", "4567", "89"}, "0123456789", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			session := NewSession(&Flow{})
			session.limits = tt.limits

			for i, data := range tt.data {
				var want error
				if i == len(tt.data)-1 && tt.flags != nil {
					want = errLimitReached
				}
				if _, err := session.AddPayload([]byte(data)); err != want {
					t.Errorf("payload %d: got error %v, want %v", i, err, want)
				}
			}

			checkPayloads(t, session.Payloads, []byte(tt.want))
			checkFlags(t, session, tt.flags...)
		})
	}
}

// Users parse the session files, so the exact output format must not change.
func TestSessionJSON(t *testing.T) {
	ts := time.Date(2024, 1, 2, 3, 4, 5, 6000, time.FixedZone("JST", 9*60*60))
	session := &Session{
		Metadata:  Metadata{Version: formatVersion},
		Timestamp: ts,
		Flow: NewTCPFlow(
			&net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 1000},
			&net.TCPAddr{IP: net.IPv4(198, 51, 100, 2), Port: 80},
		),
		Payloads: []*Payload{NewPayload(0, ts, []byte("\x00\xffhello"))},
	}

	got, err := json.Marshal(session)
	if err != nil {
		t.Fatal(err)
	}

	want := `{"_tcppc":{"version":2},"timestamp":"2024-01-02T03:04:05.000006+09:00",` +
		`"flow":{"proto":"tcp","src":"192.0.2.1","sport":1000,"dst":"198.51.100.2","dport":80},` +
		`"payloads":[{"index":0,"timestamp":"2024-01-02T03:04:05.000006+09:00","data":"AP9oZWxsbw=="}]}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestSessionFlags(t *testing.T) {
	session := NewSession(&Flow{})
	session.Metadata.Flags = []string{flagTruncatedBytes}

	got, err := json.Marshal(session.Metadata)
	if err != nil {
		t.Fatal(err)
	}

	want := `{"version":2,"flags":["truncated_bytes"]}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestString(t *testing.T) {
	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.FixedZone("JST", 9*60*60))
	flow := &Flow{"udp", net.IPv4(192, 0, 2, 1), 1000, net.IPv4(198, 51, 100, 2), 53}
	payload := NewPayload(0, ts, []byte{1, 2})
	session := &Session{Timestamp: ts, Flow: flow, Payloads: []*Payload{payload}}

	flowStr := "Flow: udp 192.0.2.1:1000 <-> 198.51.100.2:53"
	for _, tt := range []struct{ got, want string }{
		{flow.String(), flowStr},
		{payload.String(), "Payload 0: 2024-01-02T03:04:05+0900: [1 2]"},
		{session.String(), "Session: 2024-01-02T03:04:05+0900: " + flowStr + " (1 payloads)"},
	} {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}
