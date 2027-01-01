# Build for Linux even when running make on macOS.
export GOOS := linux

VERSION := $(shell git describe --tags --always --dirty)
LDFLAGS := -ldflags "-s -w -X main.version=$(VERSION)"

.PHONY: all install install-dev build format format-fix lint lint-fix vet show-usage tidy test clean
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
	go vet ./...

# Run these checks on Linux.
show-usage: build
	./dist/tcppc-go -v
	./dist/tcppc-go -h

tidy:
	go mod tidy

test:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

clean:
	rm -rf dist/ coverage.out coverage.html
