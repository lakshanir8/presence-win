# 5. Decisions and reasons

| Decision | Reason |
| --- | --- |
| Go with the standard library only | One static exe, no runtime, no admin, no installer, nothing to patch, easy to audit for SPEC 13 |
| Plain exe, no installer | Approved for this tool. A per-user autostart entry (`install`) covers launch at sign-in without elevation |
| `GetLastInputInfo` for idle | Named by the SPEC folder README, works for a standard user, reports only a tick count, never what was typed |
| Hidden window for session and power messages | The supported way to get WTS and power messages without a service or admin |
| State saved after every event | SPEC 8.4: a crash resumes the open span. The write is a temp file and rename, so a half-written file never replaces a good one |
| JSON in the Swift Codable shape (sorted keys, reference-date seconds) | A state file from either platform has the same shape |
| NDJSON spool in place of the Journal database | The Journal is a Mac component. A line per span or day start is simple, appendable and importable |
| Events carry their own times, retries keep them | Spec requirement: a delay must not move an event |
| Pause closes the open span and drops events | Same as the Mac pipeline's capture-paused rule |
| Pause and stop by control file and named event | No network, no sockets, works for a standard user in the same session |
| Owner-only ACL, SYSTEM and Administrators removed | The Mac uses 0700 and 0600. Owner only is the closest rule. CI proves an administrator is refused. Backup tools running as SYSTEM will not read it |
| Windows zone key mapped to IANA names | The Mac records `TimeZone.identifier`. Go only reports "Local" on Windows. The table covers the CLDR primary entry for each key and every name is loaded in a test. An unknown key falls back to Local |
| Tool restarts itself when the machine zone changes | Go reads the zone once at start. The calendar must follow the new zone |
| Log rotation at 1 MB, 3 files | SPEC 7.4 |
| GitHub Actions pinned to commit SHAs | SPEC 13. The tag is kept in a comment next to each SHA |
| `.gitattributes` `eol=lf` | The Windows runner checked out CRLF and `gofmt -l` flagged every file (first failed run) |
| Tests run with `-p 1` | The end to end tests start the real exe, which holds the single-instance mutex and receives real input. Packages running in parallel collided |
| End to end tests send real input with `SendInput` | A mimic would prove nothing. The test checks the real idle clock resets |
| Standard user proof with a throwaway local user | Shows the exe runs without administrator rights, and that an administrator cannot read the owner-only folder |
| The standard user proof passes `--root` | `Start-Process -Credential` keeps the caller's environment, so `%LOCALAPPDATA%` would point at the runner's profile |
| Test pauses wait 2.5 s before pausing | A span with no whole second in it is not written (as on the Mac), so the test lets it last |
| Public repository | The owner created it public and asked to push there |
| Fixtures are my own for the power log | The Mac pmset fixtures were not exported. They follow the shape and expectations of the Swift tests |
