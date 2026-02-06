# localhost-moniter

macOS-only terminal TUI (Go + Bubble Tea) that lists TCP servers listening on loopback (`127.0.0.1` / `::1`) and lets you safely terminate them.

## Requirements

- macOS
- Go (latest stable)
- `lsof` (present by default on macOS)

## Run

```bash
go mod tidy
go run .
```

## From scratch (equivalent commands)

If you’re starting in a new folder, these are the commands that would create the same setup:

```bash
go mod init localhost-moniter
go get github.com/charmbracelet/bubbletea github.com/charmbracelet/bubbles github.com/charmbracelet/lipgloss
go run .
```

## Build

```bash
go build -o localhost-killer
./localhost-killer
```

## Keys

- `↑/↓`: move selection
- `r`: refresh now
- `enter`: kill selected (SIGTERM) with confirmation
- `f`: force kill selected (SIGKILL) with confirmation
- `a`: kill all (safe) with confirmation
- `o`: open selected in browser (`http://localhost:<port>`) (best-effort)
- `q` / `ctrl+c`: quit

## Notes / limitations

- Uses `lsof -nP -iTCP -sTCP:LISTEN` for discovery.
- Only TCP LISTEN sockets are shown.
- Includes listeners bound to `127.0.0.1`/`::1` **and** wildcard binds like `*:<port>`, `0.0.0.0:<port>`, `::/:::<port>` (since they’re still reachable via `localhost`).
- Excludes specific non-loopback binds (e.g. `192.168.x.y:<port>`), because those are not guaranteed to accept connections on `localhost`.
- No privileged operations; only processes owned by the current user are displayed/managed.

