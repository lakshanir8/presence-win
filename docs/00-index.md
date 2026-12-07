# presence-win build record

This series records how the Windows presence tool was built, from an empty folder to a green CI run, so it can be rebuilt from these pages alone.

| Page | What it covers |
| --- | --- |
| [1. From zero](01-from-zero.md) | Every step and command, in order |
| [2. Architecture](02-architecture.md) | How the parts fit, data flow, folder layout |
| [3. Files](03-files.md) | Every file and every function (generated) |
| [4. Mac to Windows mapping](04-mapping.md) | Each Mac type and function and its Windows twin |
| [5. Decisions](05-decisions.md) | Each choice and the reason for it |
| [6. Tests](06-tests.md) | Every test, what it proves, its CI result (generated) |
| [7. CI and proof](07-ci-and-proof.md) | The workflow step by step, the runs, what is proven, what only the owner's machine can show |
| [evidence/](evidence/) | The raw log of the last green CI run |

Sources used: the Cadence SPEC folder (spec sections 4.6, 5, 7.4, 8.4, 13; the Mac `PresencePipeline.swift` and `PresenceStateFile.swift`; the Windows reference `PresenceMachine.swift`, `PresenceEngine.swift`, `PowerLog.swift`, `PresenceCommands.swift`; the Swift tests `PresenceMachineTests`, `PowerLogTests`, `PresenceBackfillTests`).

The Mac pmset fixtures were not exported, so the power log fixtures in the tests are written to the shape and expectations of the Swift tests.
