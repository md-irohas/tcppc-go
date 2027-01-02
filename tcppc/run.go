package tcppc

import (
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Run starts the servers and blocks until the process receives a signal.
func Run(config *Config, disableTCPServer, disableUDPServer bool) error {
	c := &config.Tcppc

	var writer *RotWriter
	if c.FileNameFmt != "" {
		writer = NewWriter(c.FileNameFmt, c.RotInt, c.RotOffset, c.Location)
		defer func() {
			if err := writer.Close(); err != nil {
				log.Printf("Failed to close the session file: %s\n", err)
			}
		}()
	} else {
		log.Printf("!!!CAUTION!!! Session data will not be written to files.\n")
	}

	if !disableTCPServer {
		limits := Limits{MaxBytes: c.MaxSessionBytes, MaxPayloads: c.MaxSessionPayloads}

		switch {
		case c.X509Cert == "" && c.X509Key == "":
			go StartTCPServer(c.Host, c.Port, writer, c.Timeout, limits)

		case c.X509Cert != "" && c.X509Key != "":
			cert, err := tls.LoadX509KeyPair(c.X509Cert, c.X509Key)
			if err != nil {
				return fmt.Errorf("failed to load X509 key pair: %w", err)
			}

			tlsConfig := &tls.Config{
				Certificates: []tls.Certificate{cert},
				// A TLS 1.3 client that closes the connection without reading
				// the session ticket resets it, and the received data is lost.
				SessionTicketsDisabled: true,
			}
			go StartTLSServer(c.Host, c.Port, tlsConfig, writer, c.Timeout, limits)

		default:
			return errors.New("both TLS certificate and key files are required for TLS, and neither for TCP")
		}
	}

	if !disableUDPServer {
		// Wait for the TCP/TLS server to start.
		time.Sleep(100 * time.Millisecond)
		go StartUDPServer(c.Host, c.Port, writer)
	}

	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)

	<-sigc
	log.Printf("Exit.")

	return nil
}
