# 6. Tests and their results

Every test, the file it lives in, what it proves, and its result in the last green CI run on `windows-latest` (run 47948500954, commit 8e686e1; log kept at `docs/evidence/ci-run-47948500954.log`). Tests marked "ported" are Swift tests from the Mac SPEC rewritten in Go.

Totals in that run: 76 PASS (tests and subtests), 0 FAIL.

| File | Test | What it proves | Result |
|---|---|---|---|
| `cmd/cadence-presence/e2e_windows_test.go` | `TestMain` |  | - -s |
| `cmd/cadence-presence/e2e_windows_test.go` | `TestE2EVersionAndHelp` |  | PASS 0.08s |
| `cmd/cadence-presence/e2e_windows_test.go` | `TestE2EDoctor` |  | PASS 0.25s |
| `cmd/cadence-presence/e2e_windows_test.go` | `TestE2ELifecycleCrashResumeAndCleanStop` | The full life of a copy: real input opens a span, a hard kill (a crash) leaves the state, the next start resumes the same span, and a clean stop closes it at that moment with the original start. | PASS 2.49s |
| `cmd/cadence-presence/e2e_windows_test.go` | `TestE2EPauseClosesTheSpanAndResumeResumes` |  | PASS 3.50s |
| `cmd/cadence-presence/e2e_windows_test.go` | `TestE2ESecondCopyIsRefused` |  | PASS 10.59s |
| `cmd/cadence-presence/e2e_windows_test.go` | `TestE2EInstallAndUninstall` |  | PASS 0.19s |
| `cmd/cadence-presence/e2e_windows_test.go` | `TestE2EBackfillFromFileIsIdempotent` |  | PASS 0.63s |
| `cmd/cadence-presence/e2e_windows_test.go` | `TestE2EBackfillReadsTheRealEventLog` | The real System event log, read through the real PowerShell path, in dry run: proves the Windows source works for a standard user and that its lines are ones the parser accepts. | PASS 3.15s |
| `cmd/cadence-presence/e2e_windows_test.go` | `TestE2ETimeZoneChangeRestartsTheTool` | Changing the machine's time zone restarts the tool so workdays follow the new zone (the Mac's calendar honours each day's own zone). The runner user is an administrator, so tzutil can change it; if it cannot, the test says so. | PASS 1.69s |
| `internal/logfile/logfile_test.go` | `TestRotatesAtTheLimitAndKeepsThree` |  | PASS 0.04s |
| `internal/presence/machine_test.go` | `TestOpensAtInputAndClosesAtTheLastActivityAfterFiveMinutes` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestFourMinutesFiftyNineIdleKeepsTheSpanAndFiveMinutesClosesIt` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestIdleInputDoesNotOpenASpan` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestBadSamplesAreIgnored` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestASpanAcrossTheBoundaryIsCutAt0400AndTheNewDayStarts` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestASpanAcrossMidnightStaysOnOneDay` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestASpanAcrossMidnightAndTheBoundaryIsCutOnlyAtTheBoundary` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestAnOvernightAwakeMachineWithNoInputDoesNotStartADay` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestSleepClosesAtTheEventAndWakeReopensOnTheNextInput` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestSleepAfterFiveMinutesWithoutInputClosesAtTheLastInput` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestASampleAfterAMissedWakeCountsAsAWake` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestLockAt1300AndUnlockAt1400` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestSamplesCarryTheLockStateWhenANotificationIsMissed` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestFastUserSwitchingActsAsLockAndUnlock` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestABackwardJumpClosesTheSpanAtTheLastInputAndStartsAgain` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestAForwardJumpClosesTheSpanAtTheLastInputBeforeIt` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestAGapUnderFiveMinutesIsNotAJump` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestARestoredSnapshotClosesAStaleSpanAtItsLastInput` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestTheSameStreamGivesTheSameOutputs` |  | PASS 0.00s |
| `internal/presence/machine_test.go` | `TestSavedShapeMatchesTheMacCodable` | Compatibility: the saved shape matches the Mac's Codable PresenceMachine (sorted keys, Swift reference dates). | PASS 0.00s |
| `internal/presence/pipeline_test.go` | `TestEventsKeepTheirOwnTimesAndOrder` |  | PASS 0.00s |
| `internal/presence/pipeline_test.go` | `TestARejectedEventIsRetriedWithItsOriginalTimeAndNothingPassesIt` |  | PASS 0.00s |
| `internal/presence/pipeline_test.go` | `TestGivesUpAfterFourTriesAndTheNextEventStillGoesIn` |  | PASS 0.00s |
| `internal/presence/pipeline_test.go` | `TestARefusalIsNotRetried` |  | PASS 0.00s |
| `internal/presence/pipeline_test.go` | `TestRetryDelayRepeatsTheLastOne` |  | PASS 0.00s |
| `internal/presence/pipeline_test.go` | `TestPausedDropsEventsAndPausingClosesTheOpenSpanNow` |  | PASS 0.00s |
| `internal/presence/pipeline_test.go` | `TestStopClosesAtTheMomentAndWaitsForTheQueue` |  | PASS 0.00s |
| `internal/presence/pipeline_test.go` | `TestStartRoutesSourceEventsAndStopStopsTheSource` |  | PASS 0.00s |
| `internal/presence/pipeline_test.go` | `TestSamplingIntervals` |  | PASS 0.00s |
| `internal/presence/pipeline_test.go` | `TestSamplerSamplesEvery30sWhileActiveAnd60sOnceIdle` |  | PASS 0.00s |
| `internal/presence/pipeline_test.go` | `TestStateFileRoundTripAndGuards` |  | PASS 0.01s |
| `internal/presence/pipeline_test.go` | `TestEngineSavesAfterEveryEventAndACrashResumesTheOpenSpan` |  | PASS 0.14s |
| `internal/presence/pipeline_test.go` | `TestAFailedWriteLeavesTheMachineAndStateAsTheyWereAndTheRetryWritesOnce` |  | PASS 0.06s |
| `internal/presence/pipeline_test.go` | `TestSpoolWriterRulesReplayCutsAndClock` |  | PASS 0.05s |
| `internal/presence/pipeline_test.go` | `TestSpoolHoldsOnlyCountsAndTimestamps` |  | PASS 0.01s |
| `internal/presence/pipeline_test.go` | `TestControlFilePausesAndResumesThePipeline` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestPowerLogNormalDay` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestPowerLogOvernightSplitsAtTheBoundary` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestPowerLogDarkWakeIsIgnored` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestPowerLogDisplayOnAndOff` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestPowerLogDaylightSavingDay` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestPowerLogMalformedLinesAreSkippedAndCounted` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestPowerLogUnsortedInputIsSortedByInstant` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestPowerLogMixedOffsetsAreInstants` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestPowerLogUnterminatedIntervalIsDroppedUnlessToday` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestPowerLogSecondWakeWithoutSleepKeepsOneInterval` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestPowerLogEventsAfterNowAreIgnored` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestPowerLogDayTable` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestPowerLogReadsTheWindowsEventLogShape` | PowerShell output shape of the Windows script: Sleep line for a boot, Wake for resume. | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestBackfillWritesPowerlogSpansAndDerivesActivity` |  | PASS 0.03s |
| `internal/presence/powerlog_test.go` | `TestBackfillSecondRunWritesNothing` |  | PASS 0.03s |
| `internal/presence/powerlog_test.go` | `TestBackfillDuplicatesInOneBatchAreWrittenOnce` |  | PASS 0.02s |
| `internal/presence/powerlog_test.go` | `TestBackfillFutureDaysAreRefusedAndNothingIsWritten` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestBackfillSpanEndingInTheFutureIsRefused` |  | PASS 0.00s |
| `internal/presence/powerlog_test.go` | `TestBackfillEmptyInputWritesNothing` |  | PASS 0.00s |
| `internal/winsys/tzmap_test.go` | `TestEveryMappedZoneLoads` |  | PASS 0.00s |
| `internal/winsys/winsys_windows_test.go` | `TestReaderReadsIdleSecondsWithoutAdmin` |  | PASS 0.00s |
| `internal/winsys/winsys_windows_test.go` | `TestRealInputResetsTheIdleClock` | Real input resets the real idle clock: this is what the sampler's samples are made of. | PASS 6.30s |
| `internal/winsys/winsys_windows_test.go` | `TestSessionSourceStartsAndStopsCleanly` |  | PASS 0.01s |
| `internal/winsys/winsys_windows_test.go` | `TestSessionWindowMapsWindowsMessagesToPresenceEvents` | The real hidden window, sent the real Windows messages, produces the right events. | PASS 0.30s |
| `internal/winsys/winsys_windows_test.go` | `TestRestrictToCurrentUserLeavesOnlyThisUser` |  | PASS 0.07s |
| `internal/winsys/winsys_windows_test.go` | `TestSingleInstanceMutex` |  | PASS 0.00s |
| `internal/winsys/winsys_windows_test.go` | `TestStopEventRoundTrip` |  | PASS 0.01s |
| `internal/winsys/winsys_windows_test.go` | `TestAutostartInstallsAndRemovesPerUserRunEntry` |  | PASS 0.05s |
| `internal/winsys/winsys_windows_test.go` | `TestEventLogIsReadableByAStandardUserCall` |  | PASS 0.48s |
| `internal/winsys/winsys_windows_test.go` | `TestTimeZoneKeyIsReadable` |  | PASS 0.00s |
