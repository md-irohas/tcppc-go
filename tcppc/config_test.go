package tcppc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const requiredKeys = `
[tcppc]
host = "192.0.2.1"
port = 1
timeout = 2
timezone = "UTC"
`

func newTestConfig() *Config {
	return &Config{Tcppc: TcppcConfig{Host: "192.0.2.1", Port: 1, Timeout: 2, Timezone: "UTC"}}
}

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "tcppc.toml")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConfigCheckAndFormat(t *testing.T) {
	for timezone, want := range map[string]*time.Location{"UTC": time.UTC, "Local": time.Local} {
		config := newTestConfig()
		config.Tcppc.Timezone = timezone
		if err := config.CheckAndFormat(); err != nil {
			t.Fatal(err)
		}
		if config.Tcppc.Location != want {
			t.Errorf("got location %v, want %v", config.Tcppc.Location, want)
		}
	}
}

func TestConfigCheckAndFormatError(t *testing.T) {
	for _, tt := range []struct {
		name   string
		modify func(*TcppcConfig)
		want   string
	}{
		{"empty host", func(c *TcppcConfig) { c.Host = "" }, "'host'"},
		{"host name", func(c *TcppcConfig) { c.Host = "localhost" }, "'host'"},
		{"port too small", func(c *TcppcConfig) { c.Port = 0 }, "'port'"},
		{"port too large", func(c *TcppcConfig) { c.Port = 65536 }, "'port'"},
		{"no timeout", func(c *TcppcConfig) { c.Timeout = 0 }, "'timeout'"},
		{"negative interval", func(c *TcppcConfig) { c.RotInt = -1 }, "'rotInt'"},
		{"negative byte limit", func(c *TcppcConfig) { c.MaxSessionBytes = -1 }, "'maxSessionBytes'"},
		{"negative payload limit", func(c *TcppcConfig) { c.MaxSessionPayloads = -1 }, "'maxSessionPayloads'"},
		{"only certificate", func(c *TcppcConfig) { c.X509Cert = "cert.pem" }, "'x509Key'"},
		{"only key", func(c *TcppcConfig) { c.X509Key = "key.pem" }, "'x509Cert'"},
		{"empty timezone", func(c *TcppcConfig) { c.Timezone = "" }, "'timezone'"},
		{"unknown timezone", func(c *TcppcConfig) { c.Timezone = "unknown" }, "timezone"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config := newTestConfig()
			tt.modify(&config.Tcppc)
			err := config.CheckAndFormat()
			if err == nil {
				t.Fatal("CheckAndFormat() succeeded")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got error %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestLoadConfig(t *testing.T) {
	path := writeConfigFile(t, requiredKeys+`
tcpFileFmt = "session.jsonl"
rotInt = 3
rotOffset = 4
maxFdNum = 5
x509Cert = "cert.pem"
x509Key = "key.pem"
maxSessionBytes = 6
maxSessionPayloads = 7
`)
	want := Config{path, TcppcConfig{
		"192.0.2.1", 1, 2, "session.jsonl", 3, 4, "UTC", time.UTC, 5, "cert.pem", "key.pem", 6, 7,
	}}

	got, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if *got != want {
		t.Errorf("got %+v, want %+v", *got, want)
	}
}

func TestLoadConfigSample(t *testing.T) {
	if _, err := LoadConfig("../tcppc.toml.orig"); err != nil {
		t.Error(err)
	}
}

func TestLoadConfigError(t *testing.T) {
	for _, tt := range []struct{ name, path, want string }{
		{"missing file", filepath.Join(t.TempDir(), "missing.toml"), "no such file"},
		{"invalid syntax", writeConfigFile(t, "[tcppc"), "toml"},
		{"wrong type", writeConfigFile(t, "[tcppc]\nport = \"1\"\n"), "string"},
		{"unknown key", writeConfigFile(t, requiredKeys+"prot = 1\n"), "prot"},
		{"unknown table", writeConfigFile(t, requiredKeys+"[tcpcp]\n"), "tcpcp"},
		{"missing key", writeConfigFile(t, "[tcppc]\nport = 1\n"), "host"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadConfig(tt.path)
			if err == nil {
				t.Fatal("LoadConfig() succeeded")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got error %q, want it to contain %q", err, tt.want)
			}
		})
	}
}
