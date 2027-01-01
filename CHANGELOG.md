# CHANGELOG

## v0

### v0.5

- v0.5.0 / 2027-01-01
    - feat!: Remove the `-L` option and the `logFile` setting. Remove `logFile` from existing configuration files.
    - feat!: Reject unknown keys in the configuration file.
    - feat!: Accept only IP addresses for `-H` and `host`.
    - feat: Validate the configuration and log it at startup.
    - fix: Disable TLS session tickets to avoid losing payloads.
    - fix: Record TLS data returned together with EOF.
    - fix: Disable MPTCP so that the TCP/TLS server can start.
    - fix: Drop UDP packets without an original destination.
    - fix: Correct session file writing, rotation, and connection end logs.
    - build: Adopt Go modules.
    - ci: Release binaries with GitHub Actions and GoReleaser.
    - docs: Add the MIT license and a security policy.

### v0.4

- v0.4.0 / 2019-11-13
    - fix: Record `tls` as the protocol in TLS session logs.

### v0.3

- v0.3.1 / 2019-05-01
    - feat: Add options to disable the TCP/TLS and UDP servers independently.
    - fix: Read integer settings from TOML correctly.
- v0.3.0 / 2019-04-17
    - feat: Add UDP capture.
    - feat: Include the time zone offset in session timestamps.

### v0.2

- v0.2.4 / 2019-02-11
    - fix: Correct TCP connection timeout handling.
    - fix: Print the version number without a label when invoked with `-v`.
- v0.2.3 / 2018-07-22
    - feat: Add the `proto` field to session data.
    - build: Add automatic restarts to the example systemd unit.
- v0.2.2 / 2018-04-20
    - fix: Correct the original destination lookup for TLS connections.
- v0.2.1 / 2018-04-18
    - fix: Close the session data writer when the program receives a shutdown signal.
- v0.2.0 / 2018-04-18
    - feat: Add TLS support and TOML configuration.
    - feat: Save session data in rotating JSON Lines files.

### v0.1

- v0.1.2 / 2017-11-09
    - feat: Add TCP connection timeouts and a configurable open file descriptor limit.
- v0.1.1 / 2017-10-18
    - fix: Exit when accepting a connection fails.
    - ci: Automate binary builds for GitHub Releases.
- v0.1.0 / 2017-10-05
    - feat: Initial release for capturing TCP payloads.
