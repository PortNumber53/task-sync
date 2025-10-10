# Changelog

## 2025-08-30

- TaskSettings normalization: persist canonical `held_out_test_clean_up` and remove legacy `held_out_test-clean_up`.
  - Implemented normalization in `pkg/models/tasks.go/GetTaskSettings()` that rewrites settings JSON:
    - If only legacy exists, rename to canonical.
    - If both exist, drop the legacy key.
  - Normalized JSON is saved back to the DB so future reads are consistent.
  - Impact: `task golden N` and rubric shell steps reliably use the canonical cleanup key.
  - Build verified: `go build ./...`.

- Rubric Shell (Golden cleanup unified):
  - `internal/process_rubric_shell.go/runTestSequence()` now executes only `tasks.settings.held_out_test_clean_up` for the Golden container (via `docker exec -w <app_folder> bash -c <cmd>`).
  - Rationale: Golden maintains an intentionally dirty working tree. We defer cleanup policy entirely to task settings and avoid any git-based cleanup.
  - Applies prior to held_out_tests.patch to ensure the baseline matches task policy. Fixes failures during `step golden N --force` caused by unintended cleanup.
  - Build verified.

## 2025-08-29

- TaskSettings compatibility: accept both `held_out_test_clean_up` and legacy `held_out_test-clean_up` keys.
  - Implemented custom JSON unmarshaller in `pkg/models/tasks.go`.
  - Ensures Golden held-out cleanup hook runs even if older configs use the hyphenated key.
  - Build verified: `go build ./...`.

- Rubric Shell (golden/--force): ensure `held_out_tests.patch` is copied and applied
  - Changed `internal/process_rubric_shell.go/runTestSequence()` to rely on filesystem presence of `held_out_tests.patch` at `basePath` instead of gating on `rsConfig.Files`.
  - This guarantees `docker cp` + `git apply` occur during `step golden N --force` even if the Files map is not populated.
  - Build verified: `go build ./...`.

## 2025-08-28

- Force/Rerun flag auto-reset across step processors
  - docker_volume_pool: After a successful force-triggered run, reset `steps.settings.docker_volume_pool.force` to false in DB.
  - model_task_check: Clear transient `Force` in memory (`config.Force=false`) before persisting updated settings/hashes.
  - docker_extract_volume: Reset `steps.settings.docker_extract_volume.force` to false after success (added alongside existing golden/original resets).
  - rubric_shell: Confirmed `rerun` is set back to false when persisting `hash_last_run`.
  - Build verified: `go build ./...`.

## 2025-08-26

- Add CLI subcommand `step original` to run rubric_shell steps in Original-only mode.
  - New handler: `cmd/HandleStepOriginal()`
  - Dispatcher wired in `cmd/HandleStep()` (subcommand: `original`)
  - Uses `internal.SetRubricRunModeForCLI("original-only")` to restrict assignments
  - Invokes `internal.ProcessSpecificStep(..., force, golden=false, original=true)`
- Help improvements: `step original --help` now shows dedicated usage via `help.PrintStepOriginalHelp()`
- Fixed accidental duplicate function definitions in `cmd/cmd.go` and cleaned up malformed code blocks
- Build verified: `go build ./...` succeeds

- Rubric Shell: removed hard-coded `ansible` subdirectory for GOLDEN `held_out_test_clean_up` execution.
  - Change: use `appFolder` as working directory in `internal/process_rubric_shell.go` to match rubric execution context.
  - Impact: avoids incorrect assumptions about repo layout and prevents accidental path-related side effects.

- Docker Volume Pool: fix stray folder creation from grading_setup_script
  - Bugfix: corrected `docker cp` destination missing colon when copying to container (`%s:/tmp/grading_setup.patch`).
  - Pathing: resolve `grading_setup_script` relative to `tasks.local_path` (aka `stepExec.BasePath`) when provided as a relative path.
  - Callers updated to pass basePath to `ApplyGitCleanupAndPatch`.
  - Build verified: `go build ./...`.
