# 7. CI and proof

Workflow `.github/workflows/ci.yml`, job `windows`, runner `windows-latest`, Go 1.24.x. Actions are pinned to SHAs:

- `actions/checkout` `11d5960a326750d5838078e36cf38b85af677262` (v4)
- `actions/setup-go` `40f1582b2485089dde7abd97c1529aa768e1baff` (v5)
- `actions/upload-artifact` `ea165f8d65b6e75b540449e92b4886f43607fa02` (v4)

| Step | What it does |
| --- | --- |
| Format check | `gofmt -l .` must print nothing |
| Vet | `go vet ./...` |
| Tests on real Windows | `go test -p 1 -count=1 -timeout 20m -v ./...`: state machine, pipeline, state file, spool, backfill, Windows APIs, end to end |
| Build exe | `-trimpath -ldflags "-s -w -H windowsgui"` |
| Smoke test | runs `dist/cadence-presence.exe --version` |
| No network code | fails if `net`, `net/http` or `crypto/tls` are in the dependency list |
| Standard user proof | `scripts/standard-user-proof.ps1`: creates a local user in the Users group only, runs version, doctor, backfill, a real event log dry run, run, status, pause, resume, stop as that user, then shows that an administrator is refused entry to the data folder and that state, spool and log exist and the folder has one owner entry |
| Checksum and upload | artifact `cadence-presence-win` with a SHA-256 file |

## Run history

| Run | Commit | Result | Cause and fix |
| --- | --- | --- | --- |
| 47943733825 | first push | failed | `gofmt -l` flagged CRLF files: added `.gitattributes` |
| 47943883648 | ac7eb08 | green | v1.01 |
| 47946016011 | ad99878 | failed | `--version` was not recognised as a command, the ACL kept SYSTEM and Administrators (icacls in one call), a pause test raced the span length. Fixed |
| 47946385477 | 3fc0e13 | failed | The standard user proof: `net user` asked a question for a long password. Fixed with a 14 character password |
| 47946655918 | 7bfa99f | failed | Test packages ran in parallel and collided on the mutex and input. Fixed with `-p 1` |
| 47946932177 | e2b9192 | failed | Standard user proof used the runner's profile path. Fixed with `--root` |
| 47947307048 | 5dd073f | failed | The proof could not list an owner-only folder as administrator. That refusal became the check, and the listing is made as the user |
| 47947654206 | 40aea26 | failed | gofmt |
| 47947781585 | c5b9aac | green | |
| 47948228789 | cf9287c | failed | The pause test closed a span in under a second, which is not written. Fixed |
| 47948500954 | 8e686e1 | green | log in `docs/evidence/` |

## What is proven on a real Windows host (the runner)

- Real input resets the real idle clock (`SendInput`), through the real reader.
- The hidden window maps nine real Windows messages to events and ignores the others.
- The exe, built the way releases are built, runs; real input opens a span and the state is saved; a hard kill (crash) leaves the span open; the next start resumes it ("resumed saved presence state"); a clean stop closes it with the original start.
- Pause closes the span and drops events; resume resumes; a second copy is refused with exit 3.
- Install and uninstall change only the HKCU Run entry.
- Backfill from a file is idempotent, refuses future spans, and the real System event log is read and parsed by the same code with no malformed lines.
- A time zone change restarts the tool and the new zone is used.
- As a standard user (not in Administrators) every command works, and the data folder is refused to an administrator.
- No network packages in the binary.

## What only the owner's own machine can show

These cannot be done on a hosted runner, and the closest proof is listed:

| Item | Closest proof done |
| --- | --- |
| A real person at the keyboard and screen locking | Real `SendInput`, and the real lock and power messages sent to the real hidden window |
| Real sleep and wake of hardware | The power messages are delivered to the real window; the event log read is real |
| Logoff, restart and shutdown while the tool runs | `WM_ENDSESSION` delivered to the real window runs the stop path |
| Behaviour under the owner's own Windows policies | Standard user proof on a clean local user |

The owner's walkthrough on his machine is the last step: `install`, sign out and in, work, lock, then `status` and read `spool\`.
