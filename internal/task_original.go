package internal

import (
	"database/sql"
	"fmt"
	"os"

	"github.com/PortNumber53/task-sync/pkg/models"
)

// RunTaskOriginal runs rubric_shell steps for a task in original-only mode.
func RunTaskOriginal(db *sql.DB, taskID int) error {
	if db == nil {
		return fmt.Errorf("db is nil")
	}
	if stepLogger == nil {
		InitStepLogger(os.Stdout)
	}
	models.InitStepLogger(os.Stdout)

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

	rows, err := db.Query(`
		SELECT s.id, s.title, s.settings, COALESCE(t.local_path, '') AS base_path
		FROM steps s
		JOIN tasks t ON s.task_id = t.id
		WHERE s.task_id = $1 AND s.settings ? 'rubric_shell'
	`, taskID)
	if err != nil {
		return fmt.Errorf("failed to list rubric_shell steps for task %d: %w", taskID, err)
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var (
			stepID   int
			title    string
			settings string
			basePath string
		)
		if err := rows.Scan(&stepID, &title, &settings, &basePath); err != nil {
			return fmt.Errorf("failed to scan step: %w", err)
		}
		se := &models.StepExec{StepID: stepID, TaskID: taskID, Title: title, Settings: settings, BasePath: basePath}
		if err := ProcessRubricShellStep(db, se, stepLogger, true /*force*/, false /*golden*/); err != nil {
			return fmt.Errorf("rubric_shell step %d failed: %w", stepID, err)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return err
	}

	if count == 0 {
		stepLogger.Printf("[ORIGINAL] No rubric_shell steps found for task %d", taskID)
	}
	stepLogger.Printf("[ORIGINAL] Completed original run for task %d (%d steps)", taskID, count)
	return nil
}
