# 4. Mac to Windows mapping

Left: what the Mac code does (`PresencePipeline.swift`, `PresenceStateFile.swift`, and the Windows reference files in the SPEC folder). Right: the Go twin and where it lives.

## Platform calls

| Mac | Windows | Where |
| --- | --- | --- |
| `CGEventSource.secondsSinceLastEventType` (idle seconds) | `GetLastInputInfo` against `GetTickCount`, wrap-safe | `winsys/idle_windows.go` `Reader` |
| Screen locked (`CGSessionCopyCurrentDictionary`) | `OpenInputDesktop` fails or is not the default desktop while the lock screen has input, plus WTS lock and unlock messages | `winsys/idle_windows.go`, `session_windows.go` |
| `NSWorkspace` sleep and wake notifications | `WM_POWERBROADCAST` (`PBT_APMSUSPEND`, `PBT_APMRESUMEAUTOMATIC`) | `winsys/session_windows.go` |
| Screen lock and unlock distributed notifications | `WM_WTSSESSION_CHANGE` (`WTS_SESSION_LOCK`, `WTS_SESSION_UNLOCK`) | `winsys/session_windows.go` |
| Fast user switch | `WTS_CONSOLE_DISCONNECT`, `WTS_CONSOLE_CONNECT` | `winsys/session_windows.go` |
| `NSWorkspace.willPowerOff`, `applicationWillTerminate`, `stopAndWait` | `WM_ENDSESSION` calls `OnEndSession`, which runs `Pipeline.StopAndWait` before the process is ended | `session_windows.go`, `run.go` |
| `PrivateFile` (0700 folders, 0600 files) | `icacls`: inheritance removed, one entry for the user's SID, SYSTEM and Administrators removed | `winsys/platform_windows.go` `RestrictToCurrentUser` |
| `~/Library/Application Support/Cadence` | `%LOCALAPPDATA%\Cadence` | `cmd/cadence-presence/common.go` `defaultRoot` |
| Journal database (GRDB) | NDJSON spool, one file per workday | `presence/spool.go` |
| `pmset -g log` | System event log through PowerShell `Get-WinEvent`, turned into the same line shape | `winsys/platform_windows.go` `ReadEventLog` |
| `TimeZone.current.identifier` | `GetDynamicTimeZoneInformation` key, mapped to IANA | `winsys/tzmap.go`, `platform_windows.go` `TimeZoneKey` |
| Launch at login (login item) | `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` | `platform_windows.go` `InstallAutostart` |
| Only one copy | named mutex | `platform_windows.go` `SingleInstance` |
| Quit the app | named stop event | `StopEvent`, `SignalStop` |
| Log rotation at 1 MB | rotating log, 3 kept | `internal/logfile` |

## Types and functions

| Mac | Go | Notes |
| --- | --- | --- |
| `PresenceMachine` and `PresenceMachine.handle` | `Machine`, `Machine.Handle` | Same rules and outputs. 18 tests ported one for one. |
| `PresenceMachine.Rules` | `Rules`, `StandardRules` | 5 s, 300 s, 04:00 |
| Codable encoding of the machine | `Machine.MarshalJSON`, `UnmarshalJSON` | Sorted keys, dates as seconds since 2001-01-01 (Swift reference date), so a Mac file and a Windows file are the same shape |
| `PresenceStateFile` (load, save) | `StateFile.Load`, `StateFile.Save` | Load kinds: none, unreadable, newer schema, loaded. 64 KB cap. Atomic temp file and rename |
| `PresenceStateFile.version` 1 | `{"machine":{...},"v":1}` | Same |
| `PresenceEngine.recordPresence` | `Engine.RecordPresence` | Machine, write, save, in that order |
| Store failures (`invalid`, `newerSchema`, transient) | `FailureKind`, `StoreFailure` | `Retry.retries` skips the first two |
| `PresencePipeline` queue and consumer | `Pipeline`, `Pipeline.consume`, `Pipeline.deliver` | In order, one at a time |
| Event timestamp taken at the event | `Pipeline.Submit` stamps `clock.Now()` | Retries keep it |
| Retry waits (2, 10, 30 s, 4 tries) | `Retry` | Injectable sleep for tests |
| `stopAndWait(timeout)` | `Pipeline.StopAndWait` | Returns false on timeout |
| Capture paused | `Pipeline.SetPaused`, `IsPaused`, `PausedUntil` | Drops events, closes the span at the pause |
| Sampler cadence | `SamplingInterval`, `Sampler` | 30 s active, 60 s idle or locked |
| `PowerLog` parser and summary | `PowerLogParser`, `SummarizePowerLog` | Spans split at the day boundary, short ones dropped |
| `recordPresence` backfill | `SpoolWriter.Backfill` | Source `powerlog`, skips spans already recorded, refuses future spans |
| `PresenceCommands` backfill command | `backfill` subcommand | `--since`, `--dry-run`, `--file`, `--json` |
| Pause control file | `Control` (`jobs/pause.json`) | `WritePause`, `WriteResume`, `Read`, `Apply` |

## Things with no Windows twin

- The Mac Journal database has no Windows equivalent here. The spool is the output and any importer reads it.
- The live idle reader's Windows twin is not in the Mac set. The SPEC folder README names `GetLastInputInfo` for it, which is what is used.
