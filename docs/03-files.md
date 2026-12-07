# 3. Every file and what it carries

Generated from the source tree at the time of writing; each exported function is listed with its own doc comment.

## `.gitattributes`

## `.github/workflows/ci.yml`

## `.gitignore`

## `LICENSE`

## `README.md`

## `cmd/cadence-presence/backfill.go` (121 lines)

- `cmdBackfill`: cmdBackfill adds presence spans from the System event log, labelled powerlog. Safe to run again: spans already recorded are skipped (SPEC 8.4; the Windows reference's `cadence presence backfill`).
- `plural`
- `clock`
- `humanBackfill`

## `cmd/cadence-presence/commands.go` (213 lines)

- `printJSON`
- `cmdStop`
- `cmdStatus`
- `cmdPause`
- `cmdResume`
- `cmdInstall`
- `cmdUninstall`
- `cmdDoctor`
- `errStr`

## `cmd/cadence-presence/common.go` (62 lines)

- `newFlags`
- `common.parse`
- `common.loc`
- `common.dir`
- `common.ensureLayout`: ensureLayout makes the folders of SPEC 7.4 that this tool uses and restricts the root to the current user.
- `common.calendar`

## `cmd/cadence-presence/e2e_windows_test.go` (455 lines)

- `TestMain`
- `runExe`
- `startExe`
- `waitFor`
- `waitStopped`
- `readState`
- `spoolAll`
- `countType`
- `logText`
- `swiftToUnix`
- `TestE2EVersionAndHelp`
- `TestE2EDoctor`
- `TestE2ELifecycleCrashResumeAndCleanStop`: The full life of a copy: real input opens a span, a hard kill (a crash) leaves the state, the next start resumes the same span, and a clean stop closes it at that moment with the original start.
- `TestE2EPauseClosesTheSpanAndResumeResumes`
- `TestE2ESecondCopyIsRefused`
- `TestE2EInstallAndUninstall`
- `TestE2EBackfillFromFileIsIdempotent`
- `twoDigits`
- `TestE2EBackfillReadsTheRealEventLog`: The real System event log, read through the real PowerShell path, in dry run: proves the Windows source works for a standard user and that its lines are ones the parser accepts.
- `TestE2ETimeZoneChangeRestartsTheTool`: Changing the machine's time zone restarts the tool so workdays follow the new zone (the Mac's calendar honours each day's own zone). The runner user is an administrator, so tzutil can change it; if it cannot, the test says so.

## `cmd/cadence-presence/main.go` (83 lines)

- `defaultRoot`
- `main`

## `cmd/cadence-presence/run.go` (131 lines)

- `cmdRun`
- `waitOrStop`

## `go.mod`

## `internal/logfile/logfile.go` (82 lines)

- `Open`
- `Writer.open`
- `Writer.rotate`
- `Writer.Write`
- `Writer.Close`

## `internal/logfile/logfile_test.go` (32 lines)

- `TestRotatesAtTheLimitAndKeepsThree`

## `internal/presence/control.go` (68 lines)

- `NewControl`
- `Control.WritePause`
- `Control.WriteResume`
- `Control.Read`: Read returns the requested pause end, or the zero time for none or unreadable.
- `Control.Apply`: Apply makes the pipeline match the file. Call it on a short timer; it only acts on a change.

## `internal/presence/engine.go` (97 lines)

- `bytesReader`
- `StoreFailure.Error`
- `NewEngine`
- `Engine.Machine`
- `Engine.RecordPresence`: RecordPresence implements Recording.

## `internal/presence/machine.go` (387 lines)

- `Kind.String`
- `Sample`
- `Simple`
- `NewMachine`
- `Machine.IsOpen`
- `first`
- `secs`
- `Machine.Handle`
- `Machine.sample`
- `Machine.closeForEvent`: closeForEvent closes at t, unless the last input was already a close's worth of idle before it. A last input on an earlier workday closes at the boundary.
- `Machine.rollOver`
- `Machine.markStarted`
- `Machine.close`
- `StandardCalendar`
- `FixedCalendar.Workday`
- `FixedCalendar.DayStart`
- `toSwift`
- `fromSwift`
- `Machine.MarshalJSON`
- `Machine.UnmarshalJSON`
- `Machine.Equal`: Equal compares two machines by instant, not by time zone representation.
- `Machine.Snapshot`

## `internal/presence/machine_test.go` (342 lines)

- `at`
- `newRun`
- `run.send`
- `run.active`
- `run.locked`
- `run.spans`
- `run.starts`
- `span`
- `started`
- `eq`
- `TestOpensAtInputAndClosesAtTheLastActivityAfterFiveMinutes`
- `TestFourMinutesFiftyNineIdleKeepsTheSpanAndFiveMinutesClosesIt`
- `TestIdleInputDoesNotOpenASpan`
- `TestBadSamplesAreIgnored`
- `TestASpanAcrossTheBoundaryIsCutAt0400AndTheNewDayStarts`
- `TestASpanAcrossMidnightStaysOnOneDay`
- `TestASpanAcrossMidnightAndTheBoundaryIsCutOnlyAtTheBoundary`
- `TestAnOvernightAwakeMachineWithNoInputDoesNotStartADay`
- `TestSleepClosesAtTheEventAndWakeReopensOnTheNextInput`
- `TestSleepAfterFiveMinutesWithoutInputClosesAtTheLastInput`
- `TestASampleAfterAMissedWakeCountsAsAWake`
- `TestLockAt1300AndUnlockAt1400`
- `TestSamplesCarryTheLockStateWhenANotificationIsMissed`
- `TestFastUserSwitchingActsAsLockAndUnlock`
- `TestABackwardJumpClosesTheSpanAtTheLastInputAndStartsAgain`
- `TestAForwardJumpClosesTheSpanAtTheLastInputBeforeIt`
- `TestAGapUnderFiveMinutesIsNotAJump`
- `TestARestoredSnapshotClosesAStaleSpanAtItsLastInput`
- `TestTheSameStreamGivesTheSameOutputs`
- `TestSavedShapeMatchesTheMacCodable`: Compatibility: the saved shape matches the Mac's Codable PresenceMachine (sorted keys, Swift reference dates).

## `internal/presence/pipeline.go` (255 lines)

- `Retry.retries`: retries: a busy, unreadable or full store may come back. A refusal by validation or a newer schema will not.
- `Retry.delay`
- `SamplingInterval`: SamplingInterval takes nil for an unknown idle time or lock state.
- `NewPipeline`
- `Pipeline.consume`
- `Pipeline.deliver`
- `Pipeline.Start`: Start starts the source. Its events go to Submit.
- `Pipeline.enqueueLocked`
- `Pipeline.Submit`: Submit queues one event at the time the clock reads now. Dropped while capture is paused, except a stop.
- `Pipeline.Drain`: Drain returns once every event queued before the call has been handled, or given up on.
- `Pipeline.Stop`: Stop stops the source, closes the open span at this moment and waits for the queue to empty.
- `Pipeline.StopAndWait`: StopAndWait is Stop for a place that cannot wait long. It gives up after timeout: the next launch closes the span at its last input from the saved state. It reports whether Stop finished.
- `Pipeline.SetPaused`: SetPaused pauses capture until until, or resumes with the zero time or a time that has passed. Pausing closes the open span now. Use a far-future time for "until resumed".
- `Pipeline.PausedUntil`: PausedUntil is when the pause ends, or the zero time when capture is not paused.
- `Pipeline.IsPaused`
- `FailureKind.String`

## `internal/presence/pipeline_test.go` (506 lines)

- `fakeClock.Now`
- `fakeClock.Set`
- `fakeClock.Advance`
- `fakeRecorder.RecordPresence`
- `newPipe`
- `TestEventsKeepTheirOwnTimesAndOrder`
- `TestARejectedEventIsRetriedWithItsOriginalTimeAndNothingPassesIt`
- `TestGivesUpAfterFourTriesAndTheNextEventStillGoesIn`
- `TestARefusalIsNotRetried`
- `TestRetryDelayRepeatsTheLastOne`
- `TestPausedDropsEventsAndPausingClosesTheOpenSpanNow`
- `TestStopClosesAtTheMomentAndWaitsForTheQueue`
- `fakeSource.Start`
- `fakeSource.Stop`
- `TestStartRoutesSourceEventsAndStopStopsTheSource`
- `TestSamplingIntervals`
- `fakeReader.Read`
- `TestSamplerSamplesEvery30sWhileActiveAnd60sOnceIdle`
- `tmp`
- `TestStateFileRoundTripAndGuards`
- `failingWriter.WritePresence`
- `spoolLines`
- `TestEngineSavesAfterEveryEventAndACrashResumesTheOpenSpan`
- `TestAFailedWriteLeavesTheMachineAndStateAsTheyWereAndTheRetryWritesOnce`
- `TestSpoolWriterRulesReplayCutsAndClock`
- `TestSpoolHoldsOnlyCountsAndTimestamps`
- `TestControlFilePausesAndResumesThePipeline`

## `internal/presence/powerlog.go` (262 lines)

- `SummarizePowerLog`
- `NewPowerLogParser`
- `PowerLogParser.Parse`: Parse: now bounds the log. Later lines are ignored, and awake time still open at the end is kept only when it started on today's workday.
- `PowerLogParser.split`: split cuts an interval at every day boundary it crosses and drops pieces under the minimum.
- `digits`
- `parseLine`: parseLine reads "YYYY-MM-DD HH:MM:SS +ZZZZ Type<TAB>detail".
- `SpoolWriter.Backfill`: Backfill adds power log spans, labelled powerlog. Safe to run again: spans already recorded are skipped, never duplicated. A span on a day after today, or ending after now, refuses the whole batch and nothing is written.

## `internal/presence/powerlog_test.go` (248 lines)

- `noon`
- `shown`
- `plParse`
- `lines`
- `same`
- `TestPowerLogNormalDay`
- `TestPowerLogOvernightSplitsAtTheBoundary`
- `TestPowerLogDarkWakeIsIgnored`
- `TestPowerLogDisplayOnAndOff`
- `TestPowerLogDaylightSavingDay`
- `TestPowerLogMalformedLinesAreSkippedAndCounted`
- `TestPowerLogUnsortedInputIsSortedByInstant`
- `TestPowerLogMixedOffsetsAreInstants`
- `TestPowerLogUnterminatedIntervalIsDroppedUnlessToday`
- `TestPowerLogSecondWakeWithoutSleepKeepsOneInterval`
- `TestPowerLogEventsAfterNowAreIgnored`
- `TestPowerLogDayTable`
- `TestPowerLogReadsTheWindowsEventLogShape`: PowerShell output shape of the Windows script: Sleep line for a boot, Wake for resume.
- `bfWriter`
- `TestBackfillWritesPowerlogSpansAndDerivesActivity`
- `TestBackfillSecondRunWritesNothing`
- `TestBackfillDuplicatesInOneBatchAreWrittenOnce`
- `TestBackfillFutureDaysAreRefusedAndNothingIsWritten`
- `TestBackfillSpanEndingInTheFutureIsRefused`
- `TestBackfillEmptyInputWritesNothing`

## `internal/presence/sampler.go` (69 lines)

- `Sampler.Start`
- `Sampler.Stop`
- `Multi.Start`
- `Multi.Stop`

## `internal/presence/spool.go` (203 lines)

- `SpoolWriter.file`
- `SpoolWriter.read`
- `uncovered`
- `SpoolWriter.append`
- `SpoolWriter.WritePresence`
- `nextDay`
- `locOf`

## `internal/presence/statefile.go` (106 lines)

- `NewStateFile`
- `StateFile.Load`
- `StateFile.Save`: Save writes the file whole and renames it into place, so a crash never leaves half a file.

## `internal/winsys/idle_windows.go` (52 lines)

- `inputDesktopAvailable`: inputDesktopAvailable is false while the lock screen or another session's secure desktop has the input.

## `internal/winsys/platform_other.go` (29 lines)

- `RestrictToCurrentUser`
- `ACLEntries`
- `SingleInstance`
- `CreateStopEvent`
- `SignalStop`
- `InstallAutostart`
- `UninstallAutostart`
- `Autostart`
- `AttachParentConsole`
- `ReadEventLog`
- `IsRunning`
- `TimeZoneKey`

## `internal/winsys/platform_windows.go` (280 lines)

- `sysExe`
- `run`
- `CurrentUserSID`: CurrentUserSID returns the SID string of the user running this process.
- `RestrictToCurrentUser`: RestrictToCurrentUser is the Windows form of folder 0700 / files 0600 (SPEC 7.4): inheritance off, full control for this user only. It needs no admin: a user always owns what they create in their own profile.
- `ACLEntries`: ACLEntries lists the "principal:rights" entries on a path, for tests and `doctor`.
- `SingleInstance`: SingleInstance takes a per-session mutex. It returns false when another copy already runs, so two processes never write the same spool. The handle is held until the process exits.
- `CreateStopEvent`
- `StopEvent.Wait`: Wait blocks up to d and reports whether the event was signalled.
- `SignalStop`: SignalStop sets the event of a running process. It reports false when none is running.
- `IsRunning`: IsRunning reports whether a copy of the tool holds the stop event.
- `TimeZoneKey`: TimeZoneKey is the Windows time zone key of the machine right now (for example "India Standard Time"). Go reads the zone once at start, so the tool restarts itself when this changes.
- `InstallAutostart`: InstallAutostart starts the tool at sign-in through the per-user Run key. No admin, nothing outside HKCU.
- `UninstallAutostart`
- `Autostart`: Autostart returns the command line registered at sign-in, or "" when not installed.
- `AttachParentConsole`: AttachParentConsole lets a windowsgui build print to the terminal it was started from.
- `ReadEventLog`: ReadEventLog runs the script through Windows PowerShell (standard user) and returns pmset-shaped lines.

## `internal/winsys/session_windows.go` (184 lines)

- `SessionSource.Start`
- `SessionSource.Stop`
- `wndProc`
- `SessionSource.loop`

## `internal/winsys/stub_other.go` (19 lines)


## `internal/winsys/tzmap.go` (50 lines)

- `IANAZone`: IANAZone is the IANA name for a Windows time zone key, or "" when the key is not in the table.
- `LocalZone`: LocalZone is the machine's zone as a named location, so the workday calendar records "Asia/Calcutta" and not "Local". When the key is unknown or the name cannot be loaded it returns time.Local.

## `internal/winsys/tzmap_test.go` (18 lines)

- `TestEveryMappedZoneLoads`

## `internal/winsys/winsys_windows_test.go` (215 lines)

- `TestReaderReadsIdleSecondsWithoutAdmin`
- `TestRealInputResetsTheIdleClock`: Real input resets the real idle clock: this is what the sampler's samples are made of.
- `TestSessionSourceStartsAndStopsCleanly`
- `TestSessionWindowMapsWindowsMessagesToPresenceEvents`: The real hidden window, sent the real Windows messages, produces the right events.
- `TestRestrictToCurrentUserLeavesOnlyThisUser`
- `TestSingleInstanceMutex`
- `TestStopEventRoundTrip`
- `TestAutostartInstallsAndRemovesPerUserRunEntry`
- `TestEventLogIsReadableByAStandardUserCall`
- `TestTimeZoneKeyIsReadable`

## `internal/wintest/inject_other.go` (3 lines)


## `internal/wintest/inject_windows.go` (56 lines)

- `Input`: Input injects one mouse move of a pixel and back plus an F15 key press, which is real input to the system: the same thing GetLastInputInfo counts. F15 does nothing in any app.
- `Window`: Window finds the hidden presence window by its class name.
- `Send`: Send delivers a window message synchronously.

## `scripts/standard-user-proof.ps1`

