# groot terminal demo — run from repository root:
#   make install && PATH="$(go env GOPATH)/bin:$PATH" bash -c "vhs docs/demo.tape"
#
# Prepend GOPATH/bin when invoking vhs so a stale Homebrew (or PATH) binary
# does not shadow the VERSION-built binary from `make install`.
# Use bash -c (not bare vhs from zsh).
#
# Do not record absolute host paths ($HOME, GOPATH, pwd). Redirect install
# output — groot's install target prints BINDIR.
#
# Requires: vhs (https://github.com/charmbracelet/vhs), make, Go toolchain.

Output docs/demo.gif

Require make

Set Shell "bash"
Env PS1 "\[\e[32m\]$ "
Env PS0 "\[\e[0m\]"
Set FontSize 14
Set Width 960
Set Height 640
Set Padding 20

Enter
Sleep 300ms

# Install VERSION-built binary (quiet: avoid printing host BINDIR)
Type "make install >/dev/null"
Enter
Sleep 2s

# Root help — 1.0.x subcommands (validate, inspect, notify test, collect --output json)
Type "groot -h"
Enter
Sleep 2s

# Version / build metadata
Type "groot --version"
Enter
Sleep 1s

# Preflight subcommand (help only; no cluster required)
Type "groot validate -h"
Enter
Sleep 1500ms

# Notify smoke subcommand (1.0.3 — no cluster required)
Type "groot notify test -h"
Enter
Sleep 1500ms

# Sample config (truncated; package-relative / portable paths only)
Type "groot --print-sample-config 2>&1 | head -n 22"
Enter
Sleep 2s

Type "exit"
Enter
Sleep 500ms
