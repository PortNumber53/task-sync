package internal

import (
    "database/sql"
    "fmt"
)

// RunTaskOriginal runs rubric_shell steps for a task in original-only mode.
func RunTaskOriginal(db *sql.DB, taskID int) error {
	if db == nil {
		return fmt.Errorf("db is nil")
	}
    EnsureStepLogger()

	var status string
	if err := db.QueryRow("SELECT status FROM tasks WHERE id = $1", taskID).Scan(&status); err != nil {
		return fmt.Errorf("failed to fetch task status: %w", err)
	}
	if status != "active" {
		return fmt.Errorf("task %d status is '%s' (must be 'active')", taskID, status)
	}

	stepLogger.Printf("[ORIGINAL] Running rubric_shell steps for task %d in original mode", taskID)

	restore := setRubricRunMode("original-only")
	defer restore()

    steps, err := ListRubricShellStepsForTask(db, taskID)
    if err != nil {
        return fmt.Errorf("failed to list rubric_shell steps for task %d: %w", taskID, err)
    }

    count := 0
    for _, se := range steps {
        if err := ProcessRubricShellStep(db, se, stepLogger, true /*force*/, false /*golden*/); err != nil {
            return fmt.Errorf("rubric_shell step %d failed: %w", se.StepID, err)
        }
        count++
    }

	if count == 0 {
		stepLogger.Printf("[ORIGINAL] No rubric_shell steps found for task %d", taskID)
	}
	stepLogger.Printf("[ORIGINAL] Completed original run for task %d (%d steps)", taskID, count)
	return nil
}
