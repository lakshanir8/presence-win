# Changelog

## 1.02
- Subcommands: run, stop, status, pause, resume, install, uninstall, backfill, doctor, version.
- Power log backfill (`backfill --since`), from the System event log or a file, idempotent.
- Pause and resume through `jobs/pause.json`; pausing closes the open span.
- Owner-only data folder (icacls), single instance, stop event, per-user autostart.
- `WM_ENDSESSION` runs the stop path. Time zone change restarts the tool. IANA zone recorded on day starts.
- Rotating log (1 MB, 3 kept).
- Tests on real Windows (real input, real window messages, ACL, registry, event log, end to end including crash and resume); standard user proof; actions pinned to SHAs.
- Build record in `docs/`.

## 1.01
- State machine, state file, pipeline, sampler, spool, Windows idle and session sources. 18 ported machine tests.
