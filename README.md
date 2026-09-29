# portman

Inspect local ports and processes on Linux. Requires `ss` from `iproute2`.

## Install

Once a release is available, download and review the installer, then run it:

```sh
curl -fsSLo install-portman.sh https://raw.githubusercontent.com/DemonAcolyte/portman/main/scripts/install.sh
sh install-portman.sh
```

Installs verified Linux `amd64`/`arm64` binary to `~/.local/bin`. Add that directory to your shell's PATH if needed:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

Or install with Go:

```sh
go install github.com/DemonAcolyte/portman@latest
```

For Go installs, add `$(go env GOPATH)/bin` (or `GOBIN`, if set) to PATH.

## Commands

```sh
portman list                   # localhost ports
portman list --port 8080       # specific localhost port
portman list --all             # all processes and ports
portman list --all --port 8080 # port on any interface
portman list --json            # machine-readable output
portman inspect 1234           # process and its visible ports
portman inspect 1234 --json    # process as JSON
portman kill                   # choose localhost process to terminate
portman kill --all             # choose from all processes
portman --help                 # full help
```

`kill` requires an interactive terminal and Linux kernel pidfd support (Linux 5.3+). It sends SIGTERM only after you select a process and confirm with `y`.
