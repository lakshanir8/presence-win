# presence-win

Standalone Windows presence tool for Cadence. It does what the Mac app's `PresencePipeline` and `PresenceStateFile` do, on Windows, as a standard user. No admin, no network, no installer.

**Version 1.01 (test build).** Owner: Lakshan I R. Copyright (c) 2026 Lakshan I R.

## What it does

- Samples idle time every 30 s while input is recent, every 60 s once idle for 5 minutes or locked (SPEC 8.4).
- Turns samples, lock/unlock, sleep/wake, session switch and shutdown into awake spans and day starts, with the same state machine as the Mac (5 s active, 300 s close, 04:00 day boundary).
- Every event keeps the time it happened. Events go to the writer one at a time, in order. A rejected event is retried (4 tries, waits of 2, 10 and 30 s) with its original time, and the events behind it wait. A refusal that cannot succeed (invalid, newer schema) is not retried.
- While capture is paused, events are dropped, and pausing closes the open span at that moment.
- The machine is saved to `state\presence-machine.json` after every event, in the same JSON shape as the Mac file (`{"machine":{...},"v":1}`, dates as Apple reference seconds). After a crash, the next launch closes the open span at its last input.

## Where things live

`%LOCALAPPDATA%\Cadence\` (per-user profile folder, readable only by you and administrators by default Windows ACLs):

| Folder | What |
| --- | --- |
| `state\` | `presence-machine.json` |
| `spool\` | `presence-YYYY-MM-DD.ndjson`, one line per span or day start |
| `logs\` | `presence.log`, delivery problems only |

## Privacy (SPEC 13)

Idle seconds and timestamps only. No keystrokes, key counts, mouse movement, app names, window titles or URLs. The binary links no network packages, and CI checks that.

## Windows APIs (all standard user)

- `GetLastInputInfo` (user32) for idle time.
- `OpenInputDesktop` to tell when the lock screen has the input.
- A hidden top-level window for `WM_WTSSESSION_CHANGE` (lock, unlock, switch user), `WM_POWERBROADCAST` (sleep, wake) and `WM_ENDSESSION` (logoff, restart, shutdown).

## Build and test

```
go test ./...
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o cadence-presence.exe ./cmd/cadence-presence
cadence-presence.exe            # runs until Ctrl+C
cadence-presence.exe --version
```

Flags: `--root` (data folder), `--tz` (IANA zone for workdays, default the machine's).

The state machine tests port `PresenceMachineTests` one for one. The pipeline, state file and spool tests cover the behaviour of `PresencePipeline.swift`, `PresenceStateFile.swift` and the Mac `recordPresence` rules.

## Licence

GPL-3.0.
