package internal

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/PortNumber53/task-sync/internal/shellbroker"
	"github.com/PortNumber53/task-sync/pkg/models"
)

// rubricRunMode controls which assignments are included by ProcessRubricShellStep
// "" (empty): default behavior for task run -> solutions only
// "golden-only": only golden container logic
var rubricRunMode string

// setRubricRunMode temporarily sets rubricRunMode and returns a restore func
func setRubricRunMode(mode string) func() {
	prev := rubricRunMode
	rubricRunMode = mode
	return func() { rubricRunMode = prev }
}

// SetRubricRunModeForCLI exposes rubricRunMode setter for CLI commands and returns
// a restore function to revert to the previous mode when done.
func SetRubricRunModeForCLI(mode string) func() {
	return setRubricRunMode(mode)
}

// processAllRubricShellSteps finds and executes all rubric_shell steps.
func processAllRubricShellSteps(db *sql.DB, logger *log.Logger, force bool, golden bool) error {
	// Query for all steps of type 'rubric_shell'.
	query := `
		SELECT s.id, s.task_id, s.title, s.settings, COALESCE(t.local_path, '') AS base_path
		FROM steps s
		JOIN tasks t ON s.task_id = t.id
		WHERE s.settings ? 'rubric_shell'
		  AND t.status = 'active'
	`
	rows, err := db.Query(query)
	if err != nil {
		return fmt.Errorf("failed to query for rubric_shell steps: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var step models.Step
		if err := rows.Scan(&step.ID, &step.TaskID, &step.Title, &step.Settings, &step.BasePath); err != nil {
			logger.Printf("failed to scan rubric_shell step: %v", err)
			continue
		}

		// Call the original processor for the individual step.
		if err := ProcessRubricShellStep(db, &models.StepExec{StepID: step.ID, TaskID: step.TaskID, Title: step.Title, Settings: step.Settings, BasePath: step.BasePath}, logger, force, golden); err != nil {
			logger.Printf("failed to process rubric_shell step %d: %v", step.ID, err)
			// Continue processing other steps even if one fails.
		}
	}

	return nil
}

// ProcessRubricShellStep handles the execution of a rubric_shell step.
func ProcessRubricShellStep(db *sql.DB, se *models.StepExec, logger *log.Logger, force bool, golden bool) error {
	// Defensive: Check parent task status before running
	var status string
	err := db.QueryRow("SELECT status FROM tasks WHERE id = $1", se.TaskID).Scan(&status)
	if err != nil {
		return fmt.Errorf("failed to fetch parent task status for step %d: %w", se.StepID, err)
	}
	if status != "active" {
		logger.Printf("Skipping execution because parent task %d status is not active (status=\"%s\")", se.TaskID, status)
		return nil
	}

	// Always reload the most up-to-date settings for this step from the DB
	var freshSettings string
	err = db.QueryRow("SELECT settings FROM steps WHERE id = $1", se.StepID).Scan(&freshSettings)
	if err != nil {
		return fmt.Errorf("failed to reload latest settings for step %d: %w", se.StepID, err)
	}
	logger.Printf("[TRACE] Reloaded latest settings for step %d from DB", se.StepID)
	se.Settings = freshSettings

	// Unmarshal the rubric shell config and handle multiple assignments
	// This struct matches the JSON structure: { "rubric_shell": { ... } }
	type stepSettings struct {
		RubricShell models.RubricShellConfig `json:"rubric_shell"`
	}
	var settings stepSettings
	logger.Printf("DEBUG: Step %d raw settings: %s", se.StepID, se.Settings)
	if err := json.Unmarshal([]byte(se.Settings), &settings); err != nil {
		return fmt.Errorf("failed to unmarshal settings: %w", err)
	}
	rsConfig := settings.RubricShell
	logger.Printf("[DEEPDEBUG] After unmarshal: step %d rsConfig.Rerun=%v, full struct=%+v", se.StepID, rsConfig.Rerun, rsConfig)

	// TEMPORARY CLEANUP: Remove legacy/misspelled fields from settings
	// - Remove 'results' (migrated to dedicated results column)
	// - Remove 'assingments' (misspelling) and 'assignments' to avoid step-level overrides
	var rawSettings map[string]interface{}
	if err := json.Unmarshal([]byte(se.Settings), &rawSettings); err == nil {
		if rubricShellRaw, ok := rawSettings["rubric_shell"].(map[string]interface{}); ok {
			cleaned := false
			if _, hasResults := rubricShellRaw["results"]; hasResults {
				logger.Printf("[CLEANUP] Removing legacy 'results' field from settings for step %d", se.StepID)
				delete(rubricShellRaw, "results")
				cleaned = true
			}
			if _, hasAssingments := rubricShellRaw["assingments"]; hasAssingments {
				logger.Printf("[CLEANUP] Removing misspelled 'assingments' field from settings for step %d", se.StepID)
				delete(rubricShellRaw, "assingments")
				cleaned = true
			}
			if _, hasAssignments := rubricShellRaw["assignments"]; hasAssignments {
				logger.Printf("[CLEANUP] Removing step-level 'assignments' field from settings for step %d", se.StepID)
				delete(rubricShellRaw, "assignments")
				cleaned = true
			}
			if cleaned {
				cleanedSettings, mErr := json.Marshal(rawSettings)
				if mErr == nil {
					if _, uErr := db.Exec("UPDATE steps SET settings = $1, updated_at = NOW() WHERE id = $2", string(cleanedSettings), se.StepID); uErr != nil {
						logger.Printf("[WARN] Failed to update cleaned settings for step %d: %v", se.StepID, uErr)
					} else {
						logger.Printf("[CLEANUP] Persisted sanitized settings for step %d", se.StepID)
						se.Settings = string(cleanedSettings)
					}
				} else {
					logger.Printf("[WARN] Failed to marshal cleaned settings for step %d: %v", se.StepID, mErr)
				}
			}
		}
	}

	// Treat rerun:true as equivalent to --force for skip logic
	effectiveForce := force || rsConfig.Rerun
	logger.Printf("[TRACE] Step %d effectiveForce=%v (force=%v, rerun=%v)", se.StepID, effectiveForce, force, rsConfig.Rerun)

	// Fetch parent task settings
	taskSettings, err := models.GetTaskSettings(db, se.TaskID)
	if err != nil {
		return fmt.Errorf("failed to fetch parent task settings: %w", err)
	}
	// --- Rubric set hash gating logic (JSON settings based) ---
	// Compare task.settings.rubric_set[criterion_id] against step.settings.rubric_shell.hash_last_run
	rubricSetHash := ""
	if taskSettings != nil && taskSettings.RubricSet != nil {
		rubricSetHash = taskSettings.RubricSet[rsConfig.CriterionID]
	}
	logger.Printf("DEBUG: Step %d skip check: rubricSetHash=%q, hashLastRun=%q, effectiveForce=%v", se.StepID, rubricSetHash, rsConfig.HashLastRun, effectiveForce)
	if rubricSetHash != "" && rsConfig.HashLastRun == rubricSetHash && !effectiveForce {
		logger.Printf("Rubric_shell step %d for criterion '%s' is up-to-date (rubric_set hash: %s); skipping execution.", se.StepID, rsConfig.CriterionID, rubricSetHash)
		return nil
	}
	logger.Printf("Rubric_shell step %d for criterion '%s' will execute: rubric_set hash now '%s', last run '%s'", se.StepID, rsConfig.CriterionID, rubricSetHash, rsConfig.HashLastRun)

	// Build assignments strictly from task.settings.containers_map (ignore any step-level assignments)
	rsConfig.Assignments = nil
	if taskSettings != nil && taskSettings.ContainersMap != nil {
		// Debug: show available containers_map entries
		logger.Printf("[TRACE] task.settings.containers_map keys: %v", func() []string {
			keys := make([]string, 0, len(taskSettings.ContainersMap))
			for k := range taskSettings.ContainersMap {
				keys = append(keys, k)
			}
			return keys
		}())
		// Solutions are included by default except in special modes.
		// Exclude when rubricRunMode is "golden-only" or "original-only".
		if rubricRunMode != "golden-only" && rubricRunMode != "original-only" {
			for i := 1; i <= 4; i++ {
				patch := fmt.Sprintf("solution%d.patch", i)
				if _, ok := rsConfig.Files[patch]; !ok {
					continue
				}
				key := fmt.Sprintf("solution%d", i)
				if c, ok := taskSettings.ContainersMap[key]; ok && c.ContainerName != "" {
					rsConfig.Assignments = append(rsConfig.Assignments, models.RubricShellAssignment{
						Patch:     patch,
						Container: c.ContainerName,
					})
				}
			}
		}

		// Golden path: include when (a) global golden flag set OR (b) golden-only mode.
		// Do NOT require golden.patch to exist here; golden mode may run without it.
		if golden || rubricRunMode == "golden-only" {
			goldenName := ""
			if c, ok := taskSettings.ContainersMap["golden"]; ok && c.ContainerName != "" {
				goldenName = c.ContainerName
			} else {
				// Fallback: infer golden container name
				infer := models.GenerateDVContainerNameForBase(se.TaskID, "golden")
				running, _ := models.CheckContainerExists(infer)
				if running {
					goldenName = infer
					logger.Printf("[GOLDEN] containers_map missing golden; inferred running container '%s'", infer)
				} else {
					logger.Printf("[GOLDEN] No golden container found in containers_map and inference '%s' not running", infer)
				}
			}
			if goldenName != "" {
				rsConfig.Assignments = append(rsConfig.Assignments, models.RubricShellAssignment{
					Patch:     "golden.patch",
					Container: goldenName,
				})
			}
		}

		// Original baseline inclusion rules:
		// - When rubricRunMode == "original-only": always include Original if present
		// - Else: include only for task run with --golden (and not golden-only mode)
		if rubricRunMode == "original-only" {
			if c, ok := taskSettings.ContainersMap["original"]; ok && c.ContainerName != "" {
				rsConfig.Assignments = append(rsConfig.Assignments, models.RubricShellAssignment{
					Patch:     "original",
					Container: c.ContainerName,
				})
			}
		} else if rubricRunMode != "golden-only" && golden {
			if c, ok := taskSettings.ContainersMap["original"]; ok && c.ContainerName != "" {
				rsConfig.Assignments = append(rsConfig.Assignments, models.RubricShellAssignment{
					Patch:     "original",
					Container: c.ContainerName,
				})
			}
		}
	}
	// If golden not enabled, ensure any accidental golden assignments are filtered out
	if !golden && rubricRunMode != "golden-only" && len(rsConfig.Assignments) > 0 {
		filtered := rsConfig.Assignments[:0]
		for _, a := range rsConfig.Assignments {
			if a.Patch == "golden.patch" {
				continue
			}
			filtered = append(filtered, a)
		}
		rsConfig.Assignments = filtered
	}

	// In original-only mode, keep only the Original assignment
	if rubricRunMode == "original-only" && len(rsConfig.Assignments) > 0 {
		filtered := rsConfig.Assignments[:0]
		for _, a := range rsConfig.Assignments {
			if a.Patch == "original" {
				filtered = append(filtered, a)
			}
		}
		rsConfig.Assignments = filtered
	}

	if len(rsConfig.Assignments) == 0 {
		logger.Printf("ERROR: No container assignments could be derived from task.settings.containers_map for step %d", se.StepID)
		return fmt.Errorf("no container assignments from task settings")
	}

	// Debug logging for assignment unmarshaling and count
	logger.Printf("Debug: Unmarshaled RubricShellConfig for step %d with %d assignments", se.StepID, len(rsConfig.Assignments))

	// After unmarshaling rsConfig, log the Files map for debugging
	logger.Printf("Debug: rsConfig.Files contents: %v", rsConfig.Files)

	// Add a warning log if rsConfig.Files is empty
	if len(rsConfig.Files) == 0 {
		logger.Printf("Warning: rsConfig.Files is empty for step %d", se.StepID)
	}

	// Add debug log for base_path
	logger.Printf("Debug: Using base_path '%s' for step %d", se.BasePath, se.StepID)

	// Initialize results storage, e.g., a map to hold results per solution
	cfg, err := LoadConfig()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	if taskSettings != nil {
		if taskSettings.PassMarker != "" {
			cfg.PassMarker = taskSettings.PassMarker
		}
		if taskSettings.FailMarker != "" {
			cfg.FailMarker = taskSettings.FailMarker
		}
	}
	if cfg.PassMarker == "" {
		cfg.PassMarker = "#__PASS__#"
	}
	if cfg.FailMarker == "" {
		cfg.FailMarker = "#__FAIL__#"
	}
	results := make(map[string]string) // Reset to string map for compatibility

	// Determine app folder for running git commands inside the container
	appFolder := "/app"
	if taskSettings != nil && taskSettings.AppFolder != "" {
		appFolder = taskSettings.AppFolder
	}

	// Use utility to resolve patch file for each container
	patchFileMap := models.GetPatchFileForContainerAssignments(rsConfig.Assignments, rsConfig.Files)

	// Iterate over each assignment and run the test sequence in parallel
	var wg sync.WaitGroup
	var resultsMu sync.Mutex
	for _, asg := range rsConfig.Assignments {
		assignment := asg // capture loop variable
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Only read container assignment and state; do NOT start/stop/recreate here.
			cmdInspect := exec.Command("docker", "inspect", "-f", "{{.State.Running}}", assignment.Container)
			inspectOutput, err := cmdInspect.Output()
			if err != nil {
				logger.Printf("ERROR: Cannot inspect container '%s': %v", assignment.Container, err)
				resultsMu.Lock()
				results[assignment.Patch] = "Error: Cannot inspect container"
				resultsMu.Unlock()
				return
			}
			if strings.TrimSpace(string(inspectOutput)) != "true" {
				logger.Printf("ERROR: Container '%s' is not running. rubric_shell will not manage lifecycle; skipping.", assignment.Container)
				resultsMu.Lock()
				results[assignment.Patch] = "Error: Container not running"
				resultsMu.Unlock()
				return
			}

			if assignment.Container == "" {
				logger.Printf("ERROR: No container assigned for solution patch '%s' in step %d. Skipping this assignment.", assignment.Patch, se.StepID)
				resultsMu.Lock()
				results[assignment.Patch] = "Error: No container assigned"
				resultsMu.Unlock()
				return
			}

			mode := "solution"
			if assignment.Patch == "golden.patch" {
				mode = "golden"
			} else if assignment.Patch == "original" {
				mode = "original"
			}

			patchFile := patchFileMap[assignment.Container]
			if mode == "solution" {
				if patchFile == "" {
					logger.Printf("ERROR: No patch file found in rsConfig.Files for container '%s' (assignment patch '%s') in step %d. Skipping.", assignment.Container, assignment.Patch, se.StepID)
					resultsMu.Lock()
					results[assignment.Patch] = "Error: No patch file found"
					resultsMu.Unlock()
					return
				}
			}

			if mode == "original" {
				logger.Printf("Processing ORIGINAL baseline in container %s for criterion %s", assignment.Container, rsConfig.CriterionID)
				output, err := runOriginalSequence(se.BasePath, appFolder, rsConfig, assignment.Container, rsConfig.Command, rsConfig.Rerun, logger)
				if err != nil {
					logger.Printf("ERROR: Test sequence failed for ORIGINAL baseline: %v", err)
					resultsMu.Lock()
					results["original"] = fmt.Sprintf("Error: %v\nOutput:\n%s", err, output)
					resultsMu.Unlock()
				} else {
                status := "Unknown"
                rubricOut := extractRubricCommandOutput(output)
                if cfg.PassMarker != "" && strings.Contains(rubricOut, cfg.PassMarker) {
                    status = "Pass"
                } else if cfg.FailMarker != "" && strings.Contains(rubricOut, cfg.FailMarker) {
                    status = "Fail"
                } else {
                    status = "Success"
                }
					resultsMu.Lock()
					results["original"] = fmt.Sprintf("%s\nOutput: %s", status, output)
					resultsMu.Unlock()
					logger.Printf("Test %s for ORIGINAL baseline: %s\nOutput: %s", status, status, output)
				}
				return
			}

			logger.Printf("Processing solution patch %s (resolved file: %s) in container %s for criterion %s", assignment.Patch, patchFile, assignment.Container, rsConfig.CriterionID)

			// Perform the test sequence: reset git, apply solution/golden patch, apply held-out tests patch, run command
			workspaceBasePath := se.BasePath
			sharedBasePath := se.BasePath
			switch assignment.Patch {
			case "golden.patch":
				workspaceBasePath = filepath.Join(workspaceBasePath, "volume_golden")
			case "original":
				workspaceBasePath = filepath.Join(workspaceBasePath, "original")
			case "solution1.patch":
				workspaceBasePath = filepath.Join(workspaceBasePath, "volume_solution1")
			case "solution2.patch":
				workspaceBasePath = filepath.Join(workspaceBasePath, "volume_solution2")
			case "solution3.patch":
				workspaceBasePath = filepath.Join(workspaceBasePath, "volume_solution3")
			case "solution4.patch":
				workspaceBasePath = filepath.Join(workspaceBasePath, "volume_solution4")
			}
			output, err := runTestSequence(workspaceBasePath, sharedBasePath, appFolder, rsConfig, assignment.Container, assignment.Patch, rsConfig.Command, rsConfig.Rerun, taskSettings.HeldOutTestCleanUp, cfg.PassMarker, cfg.FailMarker, logger)
			if err != nil {
				logger.Printf("ERROR: Test sequence failed for patch %s: %v", assignment.Patch, err)
				// Use stable key: 'golden' for golden runs, else the patch filename
				resultKey := assignment.Patch
				if assignment.Patch == "golden.patch" {
					resultKey = "golden"
				}
				resultsMu.Lock()
				results[resultKey] = fmt.Sprintf("Error: %v\nOutput:\n%s", err, output)
				resultsMu.Unlock()
			} else {
                status := "Unknown"
                rubricOut := extractRubricCommandOutput(output)
                if cfg.PassMarker != "" && strings.Contains(rubricOut, cfg.PassMarker) {
                    status = "Pass"
                } else if cfg.FailMarker != "" && strings.Contains(rubricOut, cfg.FailMarker) {
                    status = "Fail"
                } else {
                    status = "Success"
                }
				// Use stable key: 'golden' for golden runs, else the patch filename
				resultKey := assignment.Patch
				if assignment.Patch == "golden.patch" {
					resultKey = "golden"
				}
				resultsMu.Lock()
				results[resultKey] = fmt.Sprintf("%s\nOutput: %s", status, output)
				resultsMu.Unlock()
				logger.Printf("Test %s for patch %s: %s\nOutput: %s", status, assignment.Patch, status, output)
			}

			// If this was the GOLDEN container run and a held_out_test_clean_up command is configured
			// execute it now to clean up held-out test changes. Do not alter any other cleanup logic.
			// if assignment.Patch == "golden.patch" && taskSettings != nil && taskSettings.HeldOutTestCleanUp != "" {
			// 	logger.Printf("[GOLDEN] Executing held_out_test_clean_up command in container %s", assignment.Container)
			// 	// Run cleanup from appFolder to match rubric execution context used elsewhere
			// 	workDir := appFolder
			// 	cleanupCmd := exec.Command(
			// 		"docker", "exec", "-w", workDir, assignment.Container,
			// 		"bash", "-c", taskSettings.HeldOutTestCleanUp,
			// 	)
			// 	if out, cerr := cleanupCmd.CombinedOutput(); cerr != nil {
			// 		logger.Printf("[GOLDEN] WARNING: held_out_test_clean_up failed: %v\nOutput: %s", cerr, string(out))
			// 	} else {
			// 		logger.Printf("[GOLDEN] held_out_test_clean_up completed successfully")
			// 	}
			// }
		}()
	}
	wg.Wait()

	// Store results only in the dedicated results column (not in settings)
	// Remove any 'container_N' keys from results
	for k := range results {
		if strings.HasPrefix(k, "container_") {
			delete(results, k)
		}
	}

	// Store results in the dedicated results column
	logger.Printf("[TRACE] Persisting results for step %d in results column", se.StepID)
	resultsIface := make(map[string]interface{}, len(results))
	for k, v := range results {
		resultsIface[k] = v
	}
	if err := models.StoreStepResult(db, se.StepID, resultsIface); err != nil {
		logger.Printf("[ERROR] Failed to persist results in results column for step %d: %v", se.StepID, err)
		return fmt.Errorf("failed to store step results: %w", err)
	} else {
		logger.Printf("[TRACE] Successfully persisted results in results column for step %d", se.StepID)
	}

	logger.Printf("Completed processing for criterion %s with %d assignments", rsConfig.CriterionID, len(rsConfig.Assignments))

	// Persist updated hash_last_run (and reset rerun if it was set)
	if rubricSetHash != "" {
		rsConfig.HashLastRun = rubricSetHash
	}
	if rsConfig.Rerun {
		rsConfig.Rerun = false
	}
	persistSettings, err := json.Marshal(map[string]models.RubricShellConfig{"rubric_shell": rsConfig})
	if err != nil {
		logger.Printf("Failed to marshal settings for persistence on step %d: %v", se.StepID, err)
	} else {
		_, err := db.Exec("UPDATE steps SET settings = $1, updated_at = NOW() WHERE id = $2", string(persistSettings), se.StepID)
		if err != nil {
			logger.Printf("Failed to update step settings on step %d: %v", se.StepID, err)
		} else {
			logger.Printf("[TRACE] Persisted hash_last_run and settings for rubric_shell step %d.", se.StepID)
		}
	}
	return nil
}

func execContainerCommand(container, workDir, command string, logger *log.Logger) (string, error) {
	broker := shellbroker.Get()
	fullCommand := command
	if strings.TrimSpace(workDir) != "" {
		fullCommand = fmt.Sprintf("cd %s && %s", workDir, command)
	}
	var buf strings.Builder
	exitCode, err := broker.ExecStream(container, fullCommand, &buf)
	output := buf.String()
	if err != nil {
		return output, err
	}
	if exitCode != 0 {
		return output, fmt.Errorf("command exited with code %d", exitCode)
	}
	return output, nil
}

// extractRubricCommandOutput returns only the content appended under the
// "rubric command output" section from an aggregated output string.
func extractRubricCommandOutput(aggregated string) string {
    const header = "rubric command output\n"
    // If the aggregate starts with the header
    if strings.HasPrefix(aggregated, header) {
        return aggregated[len(header):]
    }
    // Find last occurrence to be robust
    if idx := strings.LastIndex(aggregated, header); idx != -1 {
        return aggregated[idx+len(header):]
    }
    // Fallback: return full aggregated output
    return aggregated
}

func runTestSequence(workspaceBasePath string, sharedBasePath string, appFolder string, rsConfig models.RubricShellConfig, container string, patch string, command string, rerun bool, heldOutCleanup string, passMarker string, failMarker string, logger *log.Logger) (string, error) {
	logger.Printf("Debug: runTestSequence workspace_base_path '%s', shared_base_path '%s' for patch %s", workspaceBasePath, sharedBasePath, patch)

	var combinedOutput strings.Builder
	appendOutput := func(section string, out string) {
		if out == "" {
			return
		}
		if combinedOutput.Len() > 0 {
			combinedOutput.WriteString("\n")
		}
		if section != "" {
			combinedOutput.WriteString(section)
			combinedOutput.WriteString("\n")
		}
		combinedOutput.WriteString(out)
		if !strings.HasSuffix(out, "\n") {
			combinedOutput.WriteString("\n")
		}
	}

	stageErrors := make([]error, 0, 4)
	appendErr := func(err error) {
		if err != nil {
			stageErrors = append(stageErrors, err)
		}
	}
	getCombinedError := func() error {
		switch len(stageErrors) {
		case 0:
			return nil
		case 1:
			return stageErrors[0]
		default:
			var sb strings.Builder
			for i, err := range stageErrors {
				if i > 0 {
					sb.WriteString("; ")
				}
				sb.WriteString(err.Error())
			}
			return fmt.Errorf("%s", sb.String())
		}
	}

    prePatchReportedFail := false

	cleanupCmds := []string{
		"sync && git checkout -- .",
		"sync && git clean -fdx",
		"sync && git reset --hard HEAD",
		"sync && git checkout -- .",
		"sync && git clean -fdx",
		"sync && git stash clear",
		fmt.Sprintf("sync && find '%s' -name '*.orig' -delete", appFolder),
		fmt.Sprintf("sync && find '%s' -name '*.rej' -delete", appFolder),
	}

	logger.Printf("[CLEANUP] Performing git cleanup in container %s", container)

	for i, cmdStr := range cleanupCmds {
		guardCmd := "if [ -e .git/index.lock ]; then echo '[guard] removing .git/index.lock'; rm -f .git/index.lock; fi"
		if _, err := execContainerCommand(container, appFolder, guardCmd, logger); err != nil {
			logger.Printf("Warning: guard before cleanup %d failed: %v", i+1, err)
		}

		if _, err := execContainerCommand(container, appFolder, cmdStr, logger); err != nil {
			logger.Printf("Warning: cleanup command %d failed: %v", i+1, err)
		}
	}

    // 1. Apply solution/golden patch (with fallbacks)
    if _, ok := rsConfig.Files[patch]; ok {
        containerPatchPath := "/tmp/" + patch
        cpOut, cpErr := exec.Command("docker", "cp", filepath.Join(sharedBasePath, patch), fmt.Sprintf("%s:%s", container, containerPatchPath)).CombinedOutput()
        if cpErr != nil {
            appendOutput("solution patch copy output", string(cpOut))
            logger.Printf("ERROR: Failed to copy solution patch %s into container %s: %v\nOutput: %s", patch, container, cpErr, string(cpOut))
            appendErr(fmt.Errorf("copy solution patch %s failed: %w", patch, cpErr))
        } else {
            if out, err := applyPatchWithFallback(container, appFolder, containerPatchPath, logger); err != nil {
                appendOutput("solution patch apply output", out)
                logger.Printf("ERROR: Solution patch %s apply failed for criterion %s: %v\nOutput: %s", patch, rsConfig.CriterionID, err, out)
                appendErr(fmt.Errorf("solution patch %s apply failed: %w", patch, err))
            } else {
                appendOutput("solution patch apply output", out)
                logger.Printf("Applied solution patch %s in container %s", patch, container)
            }
        }
    } else {
        logger.Printf("Solution patch '%s' not found in rsConfig.Files", patch)
        appendErr(fmt.Errorf("solution patch '%s' not found in rsConfig.Files", patch))
    }

	// 2. Apply held_out_tests.patch
	fullHeldOutTestsPath := filepath.Join(sharedBasePath, "held_out_tests.patch")
	if info, statErr := os.Stat(fullHeldOutTestsPath); statErr != nil {
		if os.IsNotExist(statErr) {
			appendErr(fmt.Errorf("held_out_tests.patch does not exist at %s", fullHeldOutTestsPath))
		} else {
			appendErr(fmt.Errorf("error checking held_out_tests.patch: %w", statErr))
		}
	} else {
		logger.Printf("Confirmed held_out_tests.patch exists at %s (size=%d)", fullHeldOutTestsPath, info.Size())
		containerHeldOutTestsPatchPath := "/tmp/held_out_tests.patch"
		cpOut, cpErr := exec.Command("docker", "cp", fullHeldOutTestsPath, fmt.Sprintf("%s:%s", container, containerHeldOutTestsPatchPath)).CombinedOutput()
		if cpErr != nil {
			appendOutput("held_out_tests.patch copy output", string(cpOut))
			logger.Printf("ERROR: Failed to copy held_out_tests.patch into container %s: %v\nOutput: %s", container, cpErr, string(cpOut))
			appendErr(fmt.Errorf("copy held_out_tests.patch failed: %w", cpErr))
		} else {
			if out, err := execContainerCommand(container, appFolder, fmt.Sprintf("git apply %s", containerHeldOutTestsPatchPath), logger); err != nil {
				appendOutput("held_out_tests.patch apply output", out)
				logger.Printf("ERROR: Held-out tests patch apply failed for criterion %s: %v\nOutput: %s", rsConfig.CriterionID, err, out)
				appendErr(fmt.Errorf("held-out tests patch apply failed: %w", err))
			} else {
				appendOutput("held_out_tests.patch apply output", out)
				logger.Printf("Applied held_out_tests.patch in container %s", container)
			}
		}
	}

	// 3. Run pre_patch after held_out_tests.patch
	if _, ok := rsConfig.Files["pre_patch.patch"]; ok {
		tmpPrePatchPath := "/tmp/pre_patch.patch"
		cpOut, cpErr := exec.Command("docker", "cp", filepath.Join(sharedBasePath, "pre_patch.patch"), fmt.Sprintf("%s:%s", container, tmpPrePatchPath)).CombinedOutput()
		if cpErr != nil {
			appendOutput("pre_patch.patch copy output", string(cpOut))
			logger.Printf("ERROR: Failed to copy pre_patch.patch into container %s: %v\nOutput: %s", container, cpErr, string(cpOut))
			appendErr(fmt.Errorf("copy pre_patch.patch failed: %w", cpErr))
		} else {
			cmdStr := fmt.Sprintf("chmod +x %s && %s", tmpPrePatchPath, tmpPrePatchPath)
			if out, err := execContainerCommand(container, appFolder, cmdStr, logger); err != nil {
				if passMarker != "" {
					out = strings.ReplaceAll(out, passMarker, "")
				}
				appendOutput("pre_patch.patch output", out)
				logger.Printf("ERROR: pre_patch script failed in container %s: %v\nOutput: %s", container, err, out)
				appendErr(fmt.Errorf("execute pre_patch script failed: %w", err))
				if failMarker != "" && strings.Contains(out, failMarker) {
					prePatchReportedFail = true
				}
			} else {
				if passMarker != "" {
					out = strings.ReplaceAll(out, passMarker, "")
				}
				appendOutput("pre_patch.patch output", out)
				if failMarker != "" && strings.Contains(out, failMarker) {
					prePatchReportedFail = true
				}
				logger.Printf("Executed pre_patch script in container %s", container)
			}
		}
	}
	if prePatchReportedFail {
		appendErr(fmt.Errorf("pre_patch script reported fail marker"))
		logger.Printf("Detected fail marker '%s' in pre_patch output; skipping remaining steps", failMarker)
		return combinedOutput.String(), getCombinedError()
	}

	// 4. Run rubric command
	logger.Printf("Executing rubric command in container %s: %s", container, command)
	output, err := execContainerCommand(container, appFolder, command, logger)
	appendOutput("rubric command output", output)
	if failMarker != "" && strings.Contains(output, failMarker) {
		logger.Printf("Detected fail marker '%s' in rubric command output for patch %s", failMarker, patch)
	}
	if err != nil {
		logger.Printf("Error running rubric command: %v\\nOutput:\\n%s", err, output)
		appendErr(fmt.Errorf("rubric command failed: %w", err))
	}

	// 5. Golden post-run cleanup of held-out tests (best-effort)
	if patch == "golden.patch" {
		if strings.TrimSpace(heldOutCleanup) != "" {
			logger.Printf("[GOLDEN] Post-run held_out_test_clean_up in container %s: %s", container, heldOutCleanup)
			if _, err := execContainerCommand(container, appFolder, heldOutCleanup, logger); err != nil {
				logger.Printf("[GOLDEN] WARNING: held_out_test_clean_up failed post-run: %v", err)
			} else {
				logger.Printf("[GOLDEN] held_out_test_clean_up completed successfully post-run")
			}
		} else {
			logger.Printf("[GOLDEN] No held_out_test_clean_up configured; skipping Golden post-run cleanup step")
		}
	}

	return combinedOutput.String(), getCombinedError()
}
func runOriginalSequence(basePath string, appFolder string, rsConfig models.RubricShellConfig, container string, command string, rerun bool, logger *log.Logger) (string, error) {
	var combinedOutput strings.Builder
	appendOutput := func(section string, out string) {
		if out == "" {
			return
		}
		if combinedOutput.Len() > 0 {
			combinedOutput.WriteString("\n")
		}
		if section != "" {
			combinedOutput.WriteString(section)
			combinedOutput.WriteString("\n")
		}
		combinedOutput.WriteString(out)
		if !strings.HasSuffix(out, "\n") {
			combinedOutput.WriteString("\n")
		}
	}

	stageErrors := make([]error, 0, 3)
	appendErr := func(err error) {
		if err != nil {
			stageErrors = append(stageErrors, err)
		}
	}
	getCombinedError := func() error {
		switch len(stageErrors) {
		case 0:
			return nil
		case 1:
			return stageErrors[0]
		default:
			var sb strings.Builder
			for i, err := range stageErrors {
				if i > 0 {
					sb.WriteString("; ")
				}
				sb.WriteString(err.Error())
			}
			return fmt.Errorf("%s", sb.String())
		}
	}

	// Cleanup working tree in container to a clean state
	logger.Printf("[CLEANUP][ORIGINAL] Performing git cleanup in container %s", container)
	cleanupCmds := []string{
		"sync && git checkout -- .",
		"sync && git clean -fdx",
		"sync && git reset --hard HEAD",
		"sync && git checkout -- .",
		"sync && git clean -fdx",
		"sync && git stash clear",
	}
	for i, cmdStr := range cleanupCmds {
		guardCmd := "if [ -e .git/index.lock ]; then echo '[guard] removing .git/index.lock'; rm -f .git/index.lock; fi"
		if _, err := execContainerCommand(container, appFolder, guardCmd, logger); err != nil {
			logger.Printf("[ORIGINAL] Warning: guard before cleanup %d failed: %v", i+1, err)
		}
		if _, err := execContainerCommand(container, appFolder, cmdStr, logger); err != nil {
			logger.Printf("[ORIGINAL] Warning: cleanup command %d failed: %v", i+1, err)
		}
	}

	// Apply held_out_tests.patch if available (copy from host basePath)
	fullHeldOutTestsPath := filepath.Join(basePath, "held_out_tests.patch")
	if info, statErr := os.Stat(fullHeldOutTestsPath); statErr != nil {
		if os.IsNotExist(statErr) {
			appendErr(fmt.Errorf("held_out_tests.patch does not exist at %s", fullHeldOutTestsPath))
		} else {
			appendErr(fmt.Errorf("error checking held_out_tests.patch: %w", statErr))
		}
	} else {
		logger.Printf("[ORIGINAL] Confirmed held_out_tests.patch exists at %s (size=%d)", fullHeldOutTestsPath, info.Size())
		containerHeldOutTestsPatchPath := "/tmp/held_out_tests.patch"
		cpOut, cpErr := exec.Command("docker", "cp", fullHeldOutTestsPath, fmt.Sprintf("%s:%s", container, containerHeldOutTestsPatchPath)).CombinedOutput()
		if cpErr != nil {
			appendOutput("held_out_tests.patch copy output", string(cpOut))
			logger.Printf("[ORIGINAL] ERROR: Failed to copy held_out_tests.patch into container %s: %v\nOutput: %s", container, cpErr, string(cpOut))
			appendErr(fmt.Errorf("copy held_out_tests.patch failed: %w", cpErr))
		} else {
			if out, err := execContainerCommand(container, appFolder, fmt.Sprintf("git apply %s", containerHeldOutTestsPatchPath), logger); err != nil {
				appendOutput("held_out_tests.patch apply output", out)
				logger.Printf("[ORIGINAL] ERROR: Held-out tests patch apply failed: %v\nOutput: %s", err, out)
				appendErr(fmt.Errorf("held-out tests patch apply failed: %w", err))
			} else {
				appendOutput("held_out_tests.patch apply output", out)
				logger.Printf("[ORIGINAL] Applied held_out_tests.patch in container %s", container)
			}
		}
	}

	// Run optional pre_patch script if provided in files
	if _, ok := rsConfig.Files["pre_patch.patch"]; ok {
		tmpPrePatchPath := "/tmp/pre_patch.patch"
		cpOut, cpErr := exec.Command("docker", "cp", filepath.Join(basePath, "pre_patch.patch"), fmt.Sprintf("%s:%s", container, tmpPrePatchPath)).CombinedOutput()
		if cpErr != nil {
			appendOutput("pre_patch.patch copy output", string(cpOut))
			logger.Printf("[ORIGINAL] ERROR: Failed to copy pre_patch.patch into container %s: %v\nOutput: %s", container, cpErr, string(cpOut))
			appendErr(fmt.Errorf("copy pre_patch.patch failed: %w", cpErr))
		} else {
			cmdStr := fmt.Sprintf("chmod +x %s && %s", tmpPrePatchPath, tmpPrePatchPath)
			if out, err := execContainerCommand(container, appFolder, cmdStr, logger); err != nil {
				appendOutput("pre_patch.patch output", out)
				logger.Printf("[ORIGINAL] ERROR: pre_patch script failed in container %s: %v\nOutput: %s", container, err, out)
				appendErr(fmt.Errorf("execute pre_patch script failed: %w", err))
			} else {
				appendOutput("pre_patch.patch output", out)
				logger.Printf("[ORIGINAL] Executed pre_patch script in container %s", container)
			}
		}
	}

	// Execute rubric command
	logger.Printf("Executing rubric command (ORIGINAL) in container %s: %s", container, command)
	output, err := execContainerCommand(container, appFolder, command, logger)
	appendOutput("rubric command output", output)
	if err != nil {
		logger.Printf("Error running rubric command (ORIGINAL): %v\nOutput:\n%s", err, output)
	}
	return combinedOutput.String(), getCombinedError()
}

// applyPatchWithFallback attempts multiple git apply strategies to improve resilience to
// whitespace and context issues. Returns combined output of attempts and final error (nil on success).
func applyPatchWithFallback(container, appFolder, containerPatchPath string, logger *log.Logger) (string, error) {
    // Try plain apply first
    out1, err1 := execContainerCommand(container, appFolder, fmt.Sprintf("git apply %s", containerPatchPath), logger)
    if err1 == nil {
        return out1, nil
    }
    // Retry ignoring whitespace changes
    out2, err2 := execContainerCommand(container, appFolder, fmt.Sprintf("git apply --ignore-space-change --whitespace=nowarn %s", containerPatchPath), logger)
    if err2 == nil {
        return strings.TrimSpace(out1 + "\n" + out2), nil
    }
    // As a last resort, attempt a 3-way merge apply
    out3, err3 := execContainerCommand(container, appFolder, fmt.Sprintf("git apply --3way --whitespace=nowarn %s", containerPatchPath), logger)
    if err3 == nil {
        return strings.TrimSpace(out1 + "\n" + out2 + "\n" + out3), nil
    }
    combined := strings.TrimSpace(out1 + "\n" + out2 + "\n" + out3)
    if combined == "" {
        combined = "(no output)"
    }
    return combined, err3
}

// parsePatchTouchedPaths reads a unified diff patch file at basePath/patchFileName and
// returns a de-duplicated list of file or directory paths that are touched by the patch.
func parsePatchTouchedPaths(basePath string, patchFileName string) ([]string, error) {
	patchPath := filepath.Join(basePath, patchFileName)
	f, err := os.Open(patchPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	seen := make(map[string]struct{})
	addPath := func(p string) {
		if strings.HasPrefix(p, "a/") || strings.HasPrefix(p, "b/") {
			p = p[2:]
		}
		p = strings.TrimSpace(p)
		if p == "" || p == "/dev/null" {
			return
		}
		seen[p] = struct{}{}
	}

	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "diff --git ") {
			parts := strings.Fields(line)
			if len(parts) >= 4 {
				addPath(parts[2])
				addPath(parts[3])
			}
			continue
		}
		if strings.HasPrefix(line, "+++ ") || strings.HasPrefix(line, "--- ") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				addPath(fields[1])
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	paths := make([]string, 0, len(seen))
	for p := range seen {
		paths = append(paths, p)
	}
	return paths, nil
}
