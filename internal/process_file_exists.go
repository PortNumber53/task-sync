package internal

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/PortNumber53/task-sync/pkg/models"
)

// processAllFileExistsSteps is the cron-style runner for all active file_exists steps.
func processAllFileExistsSteps(db *sql.DB, logger *log.Logger) error {
	query := `SELECT s.id, s.task_id, s.settings, t.local_path FROM steps s JOIN tasks t ON s.task_id = t.id WHERE t.status = 'active' AND t.local_path IS NOT NULL AND t.local_path <> '' AND s.settings ? 'file_exists'`
	rows, err := db.Query(query)
	if err != nil {
		logger.Println("File exists query error:", err)
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var step models.StepExec
		if err := rows.Scan(&step.StepID, &step.TaskID, &step.Settings, &step.BasePath); err != nil {
			logger.Println("Row scan error:", err)
			continue // Continue to next step
		}
		// Use a step-specific logger for clarity
		stepLogger := log.New(os.Stdout, fmt.Sprintf("STEP %d [file_exists]: ", step.StepID), log.Ldate|log.Ltime|log.Lshortfile)
		if err := ProcessFileExistsStep(db, &step, stepLogger); err != nil {
			stepLogger.Printf("Error processing step: %v", err)
		}
	}
	return nil
}

// ProcessFileExistsStep processes a single file_exists step.
func ProcessFileExistsStep(db *sql.DB, stepExec *models.StepExec, logger *log.Logger) error {
	var settings struct {
		FileExists struct {
			Files interface{} `json:"files"`
		} `json:"file_exists"`
	}
	if err := json.Unmarshal([]byte(stepExec.Settings), &settings); err != nil {
		return fmt.Errorf("failed to parse settings: %w", err)
	}

	type fileEntry struct {
		Path  string
		Stamp string
	}

	rawFiles := settings.FileExists.Files
	if rawFiles == nil {
		return fmt.Errorf("'files' key missing in 'file_exists' settings")
	}

	var files []fileEntry

	switch raw := rawFiles.(type) {
	case map[string]interface{}:
		for path, stampVal := range raw {
			stamp, _ := stampVal.(string)
			files = append(files, fileEntry{Path: path, Stamp: stamp})
		}
	case []interface{}:
		for _, item := range raw {
			if path, ok := item.(string); ok {
				files = append(files, fileEntry{Path: path})
			}
		}
	case []string:
		for _, path := range raw {
			files = append(files, fileEntry{Path: path})
		}
	default:
		return fmt.Errorf("unsupported files format")
	}

	if len(files) == 0 {
		return fmt.Errorf("'files' key missing in 'file_exists' settings")
	}

	missingFiles := make([]string, 0)
	for _, entry := range files {
		absPath := filepath.Join(stepExec.BasePath, entry.Path)
		info, err := os.Stat(absPath)
		if err != nil {
			missingFiles = append(missingFiles, entry.Path)
			continue
		}

		if entry.Stamp == "__last_modified__" {
			if info.ModTime().After(time.Now().Add(24 * time.Hour)) {
				missingFiles = append(missingFiles, entry.Path)
			}
		}
	}

	result := map[string]interface{}{
		"result": "success",
	}
	if len(missingFiles) > 0 {
		result["result"] = "failure"
		result["message"] = fmt.Sprintf("file not found: %s", strings.Join(missingFiles, ", "))
	}

	resJSON, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("failed to marshal results: %w", err)
	}

	if _, err := db.Exec("UPDATE steps SET results = $1::jsonb, updated_at = NOW() WHERE id = $2", string(resJSON), stepExec.StepID); err != nil {
		return fmt.Errorf("failed to update results: %w", err)
	}

	return nil
}
