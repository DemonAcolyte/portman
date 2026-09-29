# portman

`portman` inspects running Linux processes and network sockets.

## Requirements

- Linux
- `portman kill` requires Linux kernel pidfd support (`pidfd_open` available since upstream Linux 5.3)
- `ss` from `iproute2`, available on `PATH`
- Go version declared in `go.mod` **only when building from source**; release binaries do not need Go
- Installer needs `curl`, `tar`, `sha256sum`, and `install` (GNU coreutils)

Socket process metadata can be unavailable when current user lacks permission to inspect another process. `portman` still lists socket, with blank process fields.

## Install

After a GitHub release is published, download the installer, review it, and run it:

```sh
curl -fsSLo install-portman.sh https://raw.githubusercontent.com/DemonAcolyte/portman/main/scripts/install.sh
sh install-portman.sh
```

Installer supports Linux `amd64` and `arm64`, downloads the release archive and `checksums.txt`, verifies SHA-256, then installs to `~/.local/bin/portman` without sudo. Supply a version to pin a release, for example `sh install-portman.sh v0.1.0`. Set `PORTMAN_INSTALL_DIR` to choose another destination. Installer refuses unsupported operating systems and architectures.

If `~/.local/bin` is not on your PATH, add this to your shell configuration and restart your shell:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

Go users can instead install from the public repository:

```sh
go install github.com/DemonAcolyte/portman@latest
```

For that method, add `$(go env GOPATH)/bin` (or `GOBIN`, if set) to PATH. From a checkout, `go install .` also works.

## Run

```sh
portman list
portman list --port 8080
portman list --all
portman list --json
portman list --all --json
portman inspect 1234
portman inspect 1234 --json
portman kill
portman kill --all
```

Or run from checkout:

```sh
go run . list
go run . list --port 8080
```

Maintainers: run `sh scripts/package.sh` to create Linux `amd64`/`arm64` archives and checksums in `dist/`. `sh scripts/install_test.sh` tests a local release fixture and rejects a corrupt archive. Once changes are committed and tested, pushing a version tag such as `v0.1.0` triggers `.github/workflows/release.yml` to publish release assets. No release is published merely by adding this workflow.

## Output

By default, `list` prints only connections bound to loopback addresses (`127.0.0.0/8` or `::1`). It omits the process table, but includes each socket's PID and process name when `ss` reports them. Sockets bound to `0.0.0.0`, `::`, or `*` are not loopback-only and are hidden by default, even though they may also be reachable from localhost.

Use `list --all` to restore two-section output:

- `PROCESSES`: PID, process name, owner, command line
- `CONNECTIONS`: protocol, state, local address, separate local `PORT`, peer endpoint, PID, process name

Use `list --port <port>` to show only connections with matching local port (including bound UDP sockets). It still applies the loopback filter unless `--all` is set. Port must be between 1 and 65535.

`inspect <pid>` shows one process and connections whose reported PID matches it. The PID must be positive and the process must exist. Connections without visible PID metadata cannot be attributed to a process, so they do not appear in `inspect` output.

Use `--json` with `list` or `inspect` for machine-readable output. `list` returns `{"processes": [...], "connections": [...]}`; by default `processes` is `[]` and `connections` contains only loopback sockets. `inspect` returns `{"process": {...}, "connections": [...]}`. Empty collections appear as `[]`.

`portman` uses `/proc` for process data and `ss -tulpn` for socket data. Processes that exit or become inaccessible during scanning are omitted.

## Interactive process termination

On Linux, `portman kill` requires an interactive terminal (TTY); piped input and scripted/non-interactive termination are not supported. By default it lists only processes with visible PIDs owning loopback-bound sockets (`127.0.0.0/8` or `::1`) in an aligned table of selection number, local ports, PID, name, and command. Long commands and port lists are abbreviated in the table. Wildcard binds (`0.0.0.0`, `::`, `*`) and sockets without visible PID metadata are excluded. Use `portman kill --all` to list every eligible process instead; its port column is `-` because sockets are not scanned. PID 0 and 1 are never selectable. Select a number, then confirm the displayed target with `y` to request termination. Confirmation defaults to no; all other responses, Ctrl-C, and EOF cancel without signaling. There is no `--force` option.

`kill` pins candidate processes with Linux pidfds while showing the selector, keeps their handles through confirmation, and rechecks the selected process's start time before signaling. In default mode it also verifies that the selected PID still owns a previously shown localhost port. An exited process cannot be replaced by a new one through its pinned handle. It sends SIGTERM, a graceful termination request, not a guarantee of immediate exit. Your user must have permission to signal the selected process; otherwise the command reports an error.
