package tcppc

import (
	"path/filepath"
	"testing"
)

// The servers are not tested because IP_TRANSPARENT requires privileges.
func TestRunInvalidCertificate(t *testing.T) {
	dir := t.TempDir()
	certFile := filepath.Join(dir, "cert.pem")
	keyFile := filepath.Join(dir, "key.pem")

	for _, tt := range []struct{ name, certFile, keyFile string }{
		{"only certificate", certFile, ""},
		{"only key", "", keyFile},
		{"missing files", certFile, keyFile},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config := newTestConfig()
			config.Tcppc.X509Cert = tt.certFile
			config.Tcppc.X509Key = tt.keyFile

			if err := Run(config, false, false); err == nil {
				t.Error("Run() succeeded")
			}
		})
	}
}
