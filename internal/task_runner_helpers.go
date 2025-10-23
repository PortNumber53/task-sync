package internal

import (
    "database/sql"

    "github.com/PortNumber53/task-sync/pkg/models"
)

// ListRubricShellStepsForTask returns rubric_shell steps for a given task as StepExec entries.
func ListRubricShellStepsForTask(db *sql.DB, taskID int) ([]*models.StepExec, error) {
    rows, err := db.Query(`
        SELECT s.id, s.title, s.settings, COALESCE(t.local_path, '') AS base_path
        FROM steps s
        JOIN tasks t ON s.task_id = t.id
        WHERE s.task_id = $1 AND s.settings ? 'rubric_shell'
    `, taskID)
    if err != nil {
        return nil, err
    }
    defer rows.Close()

    var out []*models.StepExec
    for rows.Next() {
        var (
            stepID   int
            title    string
            settings string
            basePath string
        )
        if err := rows.Scan(&stepID, &title, &settings, &basePath); err != nil {
            return nil, err
        }
        se := &models.StepExec{StepID: stepID, TaskID: taskID, Title: title, Settings: settings, BasePath: basePath}
        out = append(out, se)
    }
    if err := rows.Err(); err != nil {
        return nil, err
    }
    return out, nil
}

