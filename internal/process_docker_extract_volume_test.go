package internal

import (
	"bytes"
	"io"
	"log"
	"os/exec"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PortNumber53/task-sync/pkg/models"
)

func TestProcessDockerExtractVolumeStep(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	stepExec := &models.StepExec{
		StepID:   1,
		TaskID:   1,
		Settings: `{"docker_extract_volume":{"volume_name":"task_1_volume","image_id":"test-image","app_folder":"/path/to/app"}}`,
		BasePath: "/workspace",
	}

	mock.ExpectQuery(regexp.QuoteMeta("SELECT settings FROM tasks WHERE id = $1")).
		WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"settings"}).AddRow(`{"docker":{"image_id":"test-image"}}`))

	mock.ExpectQuery(regexp.QuoteMeta("SELECT settings FROM tasks WHERE id = $1")).
		WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"settings"}).AddRow(`{"docker":{"image_id":"test-image"}}`))

	mock.ExpectExec(regexp.QuoteMeta("UPDATE tasks SET settings = $1 WHERE id = $2")).
		WithArgs(sqlmock.AnyArg(), 1).
		WillReturnResult(sqlmock.NewResult(0, 1))

	origCommand := CommandFunc
	defer func() { CommandFunc = origCommand }()
	CommandFunc = func(name string, args ...string) *exec.Cmd {
		cmd := exec.Command("true")
		cmd.Stdout = &bytes.Buffer{}
		cmd.Stderr = &bytes.Buffer{}
		return cmd
	}

	logger := log.New(io.Discard, "", 0)

	if err := ProcessDockerExtractVolumeStep(db, stepExec, logger); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}
