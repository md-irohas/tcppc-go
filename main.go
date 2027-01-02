package main

import (
	"flag"
	"fmt"
	"log"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"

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
	var showVersion, disableTCPServer, disableUDPServer bool
	var fileConfig, argsConfig, config *tcppc.Config
	var err error

	// Meta flags.
	flag.StringVar(&configFile, "c", "", "configuration file.")
	flag.BoolVar(&showVersion, "v", false, "show version and exit.")
	flag.BoolVar(&disableTCPServer, "disable-tcp-server", false, "disable TCP/TLS server.")
	flag.BoolVar(&disableUDPServer, "disable-udp-server", false, "disable UDP server.")

	// Config flags.
	argsConfig = &tcppc.Config{}
	a := &argsConfig.Tcppc
	flag.StringVar(&a.Host, "H", "0.0.0.0", "hostname to listen on.")
	flag.IntVar(&a.Port, "p", 12345, "port number to listen on.")
	flag.IntVar(&a.Timeout, "t", 60, "timeout for TCP/TLS connection.")
	flag.StringVar(&a.FileNameFmt, "w", "", "session file (JSON lines format).")
	flag.IntVar(&a.RotInt, "T", 0, "rotation interval [sec].")
	flag.IntVar(&a.RotOffset, "offset", 0, "rotation interval offset [sec].")
	flag.StringVar(&a.Timezone, "z", "Local", "timezone used for session file.")
	flag.Uint64Var(&a.MaxFdNum, "R", 0, "maximum number of file descriptors (need root priviledge).")
	flag.StringVar(&a.X509Cert, "C", "", "TLS certificate file.")
	flag.StringVar(&a.X509Key, "K", "", "TLS key file.")
	flag.IntVar(&a.MaxSessionBytes, "max-session-bytes", 1<<20,
		"maximum number of bytes per TCP/TLS session (0: no limit).")
	flag.IntVar(&a.MaxSessionPayloads, "max-session-payloads", 1000,
		"maximum number of payloads per TCP/TLS session (0: no limit).")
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

	config.PrintToLog()

	// Raise the upper limit of the number of file descriptors to handle many
	// requests such as port scannings by attackers.
	var rLimit syscall.Rlimit
	if config.Tcppc.MaxFdNum > 0 {
		rLimit.Max = config.Tcppc.MaxFdNum
		rLimit.Cur = config.Tcppc.MaxFdNum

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

	if err := tcppc.Run(config, disableTCPServer, disableUDPServer); err != nil {
		log.Fatalf("Failed to run: %s\n", err)
	}
}
