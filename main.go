package main

import (
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/md-irohas/tcppc-go/tcppc"
)

// version is injected at build time via -ldflags "-X main.version=X.Y.Z".
// See Makefile and .goreleaser.yml.
var version = ""

// getVersion omits the tag prefix so all build methods display the same release number.
// It prefers the value injected via ldflags, and falls back to the module
// version embedded by the Go toolchain (e.g. `go install pkg@version`, or
// `go build` with Go 1.24+ in a tagged VCS checkout).
func getVersion() string {
	if version != "" {
		return strings.TrimPrefix(version, "v")
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return "unknown"
}

func main() {
	var configFile string
	var showVersion, disableTcpServer, disableUdpServer bool
	var fileConfig, argsConfig, config *tcppc.Config
	var err error

	// Meta flags.
	flag.StringVar(&configFile, "c", "", "configuration file.")
	flag.BoolVar(&showVersion, "v", false, "show version and exit.")
	flag.BoolVar(&disableTcpServer, "disable-tcp-server", false, "disable TCP/TLS server.")
	flag.BoolVar(&disableUdpServer, "disable-udp-server", false, "disable UDP server.")

	// Config flags.
	argsConfig = &tcppc.Config{}
	a := &argsConfig.Tcppc
	flag.StringVar(&a.Host, "H", "0.0.0.0", "hostname to listen on.")
	flag.IntVar(&a.Port, "p", 12345, "port number to listen on.")
	flag.IntVar(&a.Timeout, "t", 60, "timeout for TCP/TLS connection.")
	flag.StringVar(&a.FileNameFmt, "w", "", "session file (JSON lines format).")
	flag.IntVar(&a.RotInt, "T", 0, "rotation interval [sec].")
	flag.IntVar(&a.RotOffset, "offset", 0, "rotation interval offset [sec].")
	flag.StringVar(&a.LogFileName, "L", "", "[deprecated] log file.")
	flag.StringVar(&a.Timezone, "z", "Local", "timezone used for session file.")
	flag.Uint64Var(&a.MaxFdNum, "R", 0, "maximum number of file descriptors (need root priviledge).")
	flag.StringVar(&a.X509Cert, "C", "", "TLS certificate file.")
	flag.StringVar(&a.X509Key, "K", "", "TLS key file.")
	flag.Parse()

	if showVersion {
		fmt.Println(getVersion())
		return
	}

	log.SetFlags(log.LstdFlags)

	// Linux only.
	if runtime.GOOS != "linux" {
		log.Fatalf("This program runs only in Linux.")
	}

	if configFile != "" {
		// The other config flags are ignored.
		fileConfig, err = tcppc.LoadConfig(configFile)
		if err != nil {
			log.Fatalf("Failed to load config from file: %s\n", err)
		}

		config = fileConfig
	} else {
		err = argsConfig.CheckAndFormat()
		if err != nil {
			log.Fatalf("Failed to load config from command-line: %s\n", err)
		}

		config = argsConfig
	}

	c := &config.Tcppc

	// This log file is deprecated.
	// The default logging package of goland does not support a function to
	// rotate log files. Therefore, the log file of this process will consume
	// huge diskspace. If your OS uses systemd-journald, it manages the
	// stdout/stderr of this process, so you should use it instead.
	if c.LogFileName != "" {
		f, err := os.OpenFile(c.LogFileName, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0640)
		if err != nil {
			log.Fatalf("Failed to open log file: %s\n", err)
		}

		log.SetOutput(f)
		log.Printf("Open log file: %s\n", c.LogFileName)
	}

	config.PrintToLog()

	// Raise the upper limit of the number of file descriptors to handle many
	// requests such as port scannings by attackers.
	var rLimit syscall.Rlimit
	if c.MaxFdNum > 0 {
		rLimit.Max = c.MaxFdNum
		rLimit.Cur = c.MaxFdNum

		err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &rLimit)
		if err != nil {
			log.Fatalf("Failed to set maximum number of file descriptors: %s\n", err)
		}
	}

	err = syscall.Getrlimit(syscall.RLIMIT_NOFILE, &rLimit)
	if err != nil {
		log.Fatalf("Failed to get maximum number of file descriptos.\n")
	}

	log.Printf("Maximum number of file descriptors: %d\n", rLimit.Cur)

	// Select mode of tcppc.
	// When both TLS certificate file and TLS key file are given, this program
	// starts listening as TLS handshaker. When none of them are given, this
	// program starts listening as TCP handshaker. Otherwise, this program
	// fails to start listening.
	var tcppcMode string
	if !disableTcpServer {
		if c.X509Cert != "" && c.X509Key != "" {
			tcppcMode = "tls"
		} else if c.X509Cert == "" && c.X509Key == "" {
			tcppcMode = "tcp"
		} else {
			log.Println("Either TLS cerfiticate or key file is given.")
			log.Println("TCP handshaker: neither TLS certificate nor TLS key files are required.")
			log.Println("TLS handshaker: both TLS certificate and TLS key files are required.")
			log.Fatalln("Abort.")
		}
	}

	var writer *tcppc.RotWriter
	if c.FileNameFmt != "" {
		log.Printf("Session data file: %s (Rotate every %d seconds w/ %d seconds offset)\n", c.FileNameFmt, c.RotInt, c.RotOffset)

		writer = tcppc.NewWriter(c.FileNameFmt, c.RotInt, c.RotOffset, c.Location)
		defer func() {
			if err := writer.Close(); err != nil {
				log.Printf("Failed to close the session file: %s\n", err)
			}
		}()
	} else {
		log.Printf("Session data file: none.\n")
		log.Printf("!!!CAUTION!!! Session data will not be written to files.\n")

		writer = nil
	}

	if !disableTcpServer {
		switch tcppcMode {
		case "tcp":
			go tcppc.StartTCPServer(c.Host, c.Port, writer, c.Timeout)

		case "tls":
			log.Printf("Certificate: %s, Key: %s\n", c.X509Cert, c.X509Key)

			cer, err := tls.LoadX509KeyPair(c.X509Cert, c.X509Key)
			if err != nil {
				log.Fatalf("Failed to load X509 key pair: %s\n", err)
			}

			config := &tls.Config{
				Certificates: []tls.Certificate{cer},
			}

			go tcppc.StartTLSServer(c.Host, c.Port, config, writer, c.Timeout)
		default:
			log.Fatalf("Unknown mode of tcppc: %s\n", tcppcMode)
		}
	}

	// Wait for TCP/TLS server to start, then start UDP server.
	if !disableUdpServer {
		time.Sleep(100 * time.Millisecond)
		go tcppc.StartUDPServer(c.Host, c.Port, writer)
	}

	// Wait for SIGNAL.
	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)

	<-sigc
	log.Printf("Exit.")
}
