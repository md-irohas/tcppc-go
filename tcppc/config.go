package tcppc

import (
	"errors"
	"fmt"
	"log"
	"os"
	"reflect"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/pelletier/go-toml/v2"
)

// Config is the root of the configuration.
type Config struct {
	// File that has this configuration. Empty if it is not from a file.
	Filename string `toml:"-"`

	Tcppc TcppcConfig `toml:"tcppc"`
}

// TcppcConfig is the main section of the configuration.
// Host must be an IP address because the servers would listen on all addresses
// if it could not be parsed.
type TcppcConfig struct {
	Host        string         `toml:"host" validate:"ip"`
	Port        int            `toml:"port" validate:"gte=1,lte=65535"`
	Timeout     int            `toml:"timeout" validate:"gte=1"` // In seconds.
	FileNameFmt string         `toml:"tcpFileFmt"`
	RotInt      int            `toml:"rotInt" validate:"gte=0"` // In seconds.
	RotOffset   int            `toml:"rotOffset"`               // In seconds.
	Timezone    string         `toml:"timezone" validate:"required"`
	Location    *time.Location `toml:"-"` // Set from Timezone.
	MaxFdNum    uint64         `toml:"maxFdNum"`
	X509Cert    string         `toml:"x509Cert" validate:"required_with=X509Key"`
	X509Key     string         `toml:"x509Key" validate:"required_with=X509Cert"`

	// Limits for each TCP/TLS session. Zero means no limit.
	MaxSessionBytes    int `toml:"maxSessionBytes" validate:"gte=0"`
	MaxSessionPayloads int `toml:"maxSessionPayloads" validate:"gte=0"`
}

// CheckAndFormat checks the values and sets Location.
func (c *Config) CheckAndFormat() error {
	t := &c.Tcppc

	validate := validator.New()
	// Report the key names in the config file instead of the field names.
	validate.RegisterTagNameFunc(func(f reflect.StructField) string {
		return f.Tag.Get("toml")
	})
	if err := validate.Struct(c); err != nil {
		return err
	}

	// The timezone tag of validator is not used because it rejects "Local".
	loc, err := time.LoadLocation(t.Timezone)
	if err != nil {
		return fmt.Errorf("invalid timezone: %w", err)
	}
	t.Location = loc

	return nil
}

func (c *Config) PrintToLog() {
	t := &c.Tcppc

	log.Printf("==== TCPPC Config ====\n")
	log.Printf("- Filename: %s\n", c.Filename)
	log.Printf("- TCPPC:\n")
	log.Printf("  - host: %s\n", t.Host)
	log.Printf("  - port: %d\n", t.Port)
	log.Printf("  - timeout: %d\n", t.Timeout)
	log.Printf("  - tcpFileFmt: %s\n", t.FileNameFmt)
	log.Printf("  - rotInt: %d\n", t.RotInt)
	log.Printf("  - rotOffset: %d\n", t.RotOffset)
	log.Printf("  - timezone: %s\n", t.Timezone)
	log.Printf("  - maxFdNum: %d\n", t.MaxFdNum)
	log.Printf("  - x509Cert: %s\n", t.X509Cert)
	log.Printf("  - x509Key: %s\n", t.X509Key)
	log.Printf("  - maxSessionBytes: %d\n", t.MaxSessionBytes)
	log.Printf("  - maxSessionPayloads: %d\n", t.MaxSessionPayloads)
	log.Printf("======================\n")
}

// LoadConfig loads and checks the configuration file.
func LoadConfig(filename string) (*Config, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	config := &Config{Filename: filename}

	// Reject unknown keys because a typo would otherwise be ignored silently.
	if err := toml.NewDecoder(file).DisallowUnknownFields().Decode(config); err != nil {
		// Only String contains the position and the name of the unknown keys.
		var missingErr *toml.StrictMissingError
		if errors.As(err, &missingErr) {
			return nil, fmt.Errorf("unknown keys:\n%s", missingErr.String())
		}
		return nil, err
	}

	if err := config.CheckAndFormat(); err != nil {
		return nil, fmt.Errorf("invalid config values: %w", err)
	}

	return config, nil
}
