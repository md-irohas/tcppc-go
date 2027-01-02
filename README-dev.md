# tcppc-go (for Developers)

This README is for developers working on `tcppc-go`.


## Dev Tools and Tasks

- Use `go mod` for dependency management, `golangci-lint` (v2) for formatting and linting, `go vet` for static analysis, and `go test` for testing.
- Follow the Go Doc Comments conventions. Start comments for exported symbols with the symbol name.
- Use `make` to run development tasks.

Run the following tasks for formatting checks, linting, static analysis, and testing.

```sh
$ make format
$ make lint
$ make vet
$ make test
```

Run the following tasks to apply formatting and automatic lint fixes.

```sh
$ make format-fix
$ make lint-fix
```

After adding or removing dependencies, run the following tasks to update `go.mod` and `go.sum`.

```sh
# Update dependencies.
$ go get -u ./...
# Tidy go.mod and go.sum.
$ make tidy
```


## End-to-end tests

The tests in [e2e_test.go](e2e_test.go) send TCP, TLS, and UDP traffic to the built binary through TPROXY and check that the original destination ports are recorded.
They are behind the `e2e` build tag, so `make test` does not run them.

```sh
$ make test-e2e
```

The task requires Linux, `iptables`, and root privileges for TPROXY. It uses `sudo` to run the tests in a temporary network namespace, so the network settings of the host are not changed.

On Linux systems that allow unprivileged user namespaces, the tests can also run without `sudo`.

```sh
$ make test-e2e E2E_UNSHARE="unshare --map-root-user --net"
```
