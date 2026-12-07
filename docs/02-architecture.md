# 2. Architecture

```
 GetLastInputInfo --> Sampler (30 s, 60 s idle or locked) --+
 hidden window: WTS lock/unlock/connect/disconnect,         +--> Multi --> Pipeline --> Engine --> Machine --> SpoolWriter
 power suspend/resume, end session ------------------------+               |              |                      (spool/*.ndjson)
                                                                            |              +--> StateFile (state/presence-machine.json, after every event)
 jobs/pause.json --> Control.Apply --> Pipeline.SetPaused -----------------+
```

- **Event**: a kind (sample, lock, unlock, sleep, wake, stop and so on) with the time it happened. The time is taken when the event is submitted and travels with it.
- **Pipeline**: a FIFO queue with one consumer. Events are delivered one at a time, in order. A rejected delivery is retried with the same event and the same original time, and the events behind it wait. Invalid and newer-schema refusals are not retried. While paused, events are dropped (a stop is still taken), and pausing closes the open span at that moment.
- **Engine**: calls the machine, hands its outputs (day started, span) to the writer, and saves the machine after every event. A crash between two events loses nothing: the saved machine still holds the open span, and the next launch resumes it.
- **Machine**: pure. It takes an event and an instant and returns outputs. Rules: 5 s active threshold, 300 s close idle, 04:00 workday boundary, sampling every 30 s when active and 60 s when idle or locked. A span that is not longer than zero is not written, as on the Mac.
- **Calendar**: maps an instant to a workday and its zone, using `--tz` or else the machine's IANA zone.

## Folder layout (`%LOCALAPPDATA%\Cadence`, SPEC 7.4)

| Folder | Content | Mac twin |
| --- | --- | --- |
| `state\` | `presence-machine.json` | `~/Library/Application Support/Cadence/state/` |
| `spool\` | `presence-YYYY-MM-DD.ndjson` | the Journal database rows |
| `jobs\` | `pause.json` | the pause control file |
| `logs\` | `presence.log` (1 MB, 3 kept) | `logs/` |

The root is owner only: inheritance removed, one entry for the current user, SYSTEM and Administrators removed too. This matches the Mac's 0700 folders and 0600 files. CI proves that an administrator is refused entry.

## Privacy (SPEC 13)

Idle seconds and timestamps only. No keystrokes, key counts, pointer movement, window titles, app names or URLs are read or stored. The binary links no network packages, and CI fails if `net`, `net/http` or `crypto/tls` appear in its dependency list.
