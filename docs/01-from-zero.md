# 1. From zero

Everything below was done on a Linux workspace with Go 1.26 for editing and cross-checks, and verified on GitHub's `windows-latest` runner. Go is the only language. There are no third-party modules (`go.mod` has no `require`).

## 1.1 Tools

- Go 1.24 or newer (CI uses 1.24.x) and Git. PowerShell 7 (present on the runner) runs the standard user proof.
- All free: Go, Git, GitHub Actions on a public repository.

## 1.2 Create the project

```
mkdir cpw && cd cpw
git init -b v1.01-test
go mod init github.com/lakshanir8/presence-win        # go 1.24, no dependencies
printf '* text=auto eol=lf\n' > .gitattributes         # CRLF checkouts break gofmt -l on Windows runners
printf 'dist/\n*.exe\n*.ndjson\npresence-machine.json\n' > .gitignore
```

Add the GPL-3.0 text as `LICENSE`.

## 1.3 Write the code in this order

Page 3 lists what is in each file.

1. `internal/presence/machine.go`: the state machine (port of `PresenceMachine.swift`). Check: port the 18 tests of `PresenceMachineTests` into `machine_test.go` and run `go test ./internal/presence -run Machine`.
2. `internal/presence/statefile.go`: `state/presence-machine.json`, `{"machine":{...},"v":1}`, 64 KB cap, written to a temp file then renamed.
3. `internal/presence/engine.go`: `RecordPresence` runs the machine, writes through a `Writer`, and saves the state after every event.
4. `internal/presence/spool.go`: the NDJSON writer, one file per workday. It replaces the Mac's Journal database.
5. `internal/presence/pipeline.go`: the ordered queue, retries (4 tries, waits 2, 10, 30 s), invalid and newer-schema failures not retried, pause drops events, stop and drain. Tests in `pipeline_test.go`.
6. `internal/presence/sampler.go`: the 30 s and 60 s idle sampler.
7. `internal/winsys/idle_windows.go`: `GetLastInputInfo` and `OpenInputDesktop`.
8. `internal/winsys/session_windows.go`: a hidden window that turns lock, unlock, connect, disconnect, suspend, resume and end-session messages into events.
9. `internal/presence/powerlog.go`: the power log parser and `SpoolWriter.Backfill` (ports of `PowerLog.swift` and `PresenceCommands.swift`). Tests in `powerlog_test.go`.
10. `internal/presence/control.go`: pause and resume through `jobs/pause.json`.
11. `internal/logfile`: `logs/presence.log`, rotated at 1 MB, three kept.
12. `internal/winsys/platform_windows.go`: owner-only ACL (icacls), single-instance mutex, stop event, autostart (HKCU Run), time zone key, System event log reader.
13. `internal/winsys/tzmap.go`: Windows zone key to IANA name.
14. `internal/wintest`: real `SendInput` helpers, used by tests only.
15. `cmd/cadence-presence`: `main.go` (dispatch), `run.go`, `commands.go` (stop, status, pause, resume, install, uninstall, doctor), `backfill.go`, `common.go`.
16. Tests that run on real Windows: `internal/winsys/winsys_windows_test.go`, `cmd/cadence-presence/e2e_windows_test.go`.
17. `scripts/standard-user-proof.ps1` and `.github/workflows/ci.yml`.

## 1.4 Check locally

```
gofmt -l .                      # must print nothing
go vet ./...
GOOS=windows go vet ./...       # compile check for the Windows files
go test ./...                   # portable tests; the Windows-only tests are behind build tags
```

## 1.5 Build the exe

```
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/cadence-presence.exe ./cmd/cadence-presence
```

`-H windowsgui` makes it a background program with no console window. Output still reaches a pipe or file when redirected: `AttachParentConsole` leaves redirected handles alone and attaches to the parent console otherwise.

## 1.6 Publish and run CI

Create the public repository `lakshanir8/presence-win`, add it as the push target, and push the branch `v1.01-test` with a personal access token passed as an HTTP `Authorization: Basic` header (`x-access-token:<token>`, base64). No password login is used. The workflow runs on every push; page 7 lists each step.

## 1.7 Use it

```
cadence-presence run                       # the autostart entry does this at sign-in
cadence-presence status [--json]
cadence-presence pause --minutes 30        # or --until-resumed
cadence-presence resume
cadence-presence stop
cadence-presence backfill --since 2026-11-01 [--dry-run] [--file power.log] [--json]
cadence-presence install | uninstall       # per-user autostart, HKCU Run
cadence-presence doctor
cadence-presence version
```

Global flags: `--root DIR` (default `%LOCALAPPDATA%\Cadence`) and `--tz ZONE` (default: the machine's zone as an IANA name).
