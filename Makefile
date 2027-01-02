# Build for Linux even when running make on macOS.
export GOOS := linux

VERSION := $(shell git describe --tags --always --dirty)
LDFLAGS := -ldflags "-s -w -X main.version=$(VERSION)"

# Command to run the end-to-end tests in a new network namespace, which keeps the
# iptables rules away from the host.
E2E_UNSHARE ?= sudo unshare --net

.PHONY: all install install-dev build format format-fix lint lint-fix vet show-usage tidy test test-e2e clean
all: build

install:
	go mod download

install-dev: install
	@command -v golangci-lint >/dev/null || \
		echo "Install golangci-lint from https://golangci-lint.run/docs/welcome/install/"

build:
	go build $(LDFLAGS) -o dist/tcppc-go .

format:
	golangci-lint fmt --diff

format-fix:
	golangci-lint fmt

lint:
	golangci-lint run

lint-fix:
	golangci-lint run --fix

vet:
	go vet -tags e2e ./...

# Run these checks on Linux.
show-usage: build
	./dist/tcppc-go -v
	./dist/tcppc-go -h

tidy:
	go mod tidy

test:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

# Run on Linux. The address and the port must match those in e2e_test.go.
test-e2e:
	go build -race -o dist/tcppc-go-e2e .
	go test -c -tags e2e -o dist/e2e.test .
	$(E2E_UNSHARE) sh -ec ' \
		ip link set lo up; \
		for proto in tcp udp; do \
			iptables -t mangle -A PREROUTING -i lo -p $$proto -d 127.0.0.2 \
				-j TPROXY --tproxy-mark 0x1/0x1 --on-ip 127.0.0.2 --on-port 12345; \
		done; \
		TCPPC_E2E_BIN=$(CURDIR)/dist/tcppc-go-e2e ./dist/e2e.test -test.v -test.run TestTPROXY'

clean:
	rm -rf dist/ coverage.out coverage.html
