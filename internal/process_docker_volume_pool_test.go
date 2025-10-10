package internal

import (
	"database/sql"
	"io"
	"log"
	"testing"

	"github.com/PortNumber53/task-sync/pkg/models"
)

// TestProcessDockerVolumePoolStep tests the trigger logic for docker_volume_pool step.
func TestProcessDockerVolumePoolStep(t *testing.T) {
	// Test case for force flag (no dependencies)
	t.Run("ForceFlagSet", func(t *testing.T) {
		origGet := getTaskSettingsFn
		origRun := runVolumePoolStepFn
		origCheckImg := checkImageTriggersFn
		origCheckContainer := checkContainerExistsFn
		origCheckVolume := checkVolumeExistsFn
		origCheckFile := checkFileHashesFn
		origApply := applyGitCleanupAndPatchFn
		t.Cleanup(func() {
			getTaskSettingsFn = origGet
			runVolumePoolStepFn = origRun
			checkImageTriggersFn = origCheckImg
			checkContainerExistsFn = origCheckContainer
			checkVolumeExistsFn = origCheckVolume
			checkFileHashesFn = origCheckFile
			applyGitCleanupAndPatchFn = origApply
		})

		getTaskSettingsFn = func(_ *sql.DB, _ int) (*models.TaskSettings, error) {
			return &models.TaskSettings{}, nil
		}
		runCalls := 0
		runVolumePoolStepFn = func(_ *sql.DB, se *models.StepExec, _ *log.Logger) error {
			runCalls++
			if se == nil {
				t.Fatalf("expected step exec, got nil")
			}
			return nil
		}
		checkImageTriggersFn = func(_ *sql.DB, _ *models.StepExec, _ *models.DockerVolumePoolConfig, _ *log.Logger) (bool, error) {
			return false, nil
		}

		stepExec := &models.StepExec{StepID: 7, TaskID: 1, Settings: `{"docker_volume_pool":{"force":true}}`}
		logger := log.New(io.Discard, "", 0)

		if err := ProcessDockerVolumePoolStep(nil, stepExec, logger); err != nil {
			t.Fatalf("expected no error with force flag, got %v", err)
		}
		if runCalls != 1 {
			t.Fatalf("expected runVolumePoolStepFn to be called once, got %d", runCalls)
		}
	})

	// Test case for file hash change trigger
	t.Run("FileHashChangeTrigger", func(t *testing.T) {
		origGet := getTaskSettingsFn
		origRun := runVolumePoolStepFn
		origCheckImg := checkImageTriggersFn
		origCheckContainer := checkContainerExistsFn
		origCheckVolume := checkVolumeExistsFn
		origCheckFile := checkFileHashesFn
		origApply := applyGitCleanupAndPatchFn
		t.Cleanup(func() {
			getTaskSettingsFn = origGet
			runVolumePoolStepFn = origRun
			checkImageTriggersFn = origCheckImg
			checkContainerExistsFn = origCheckContainer
			checkVolumeExistsFn = origCheckVolume
			checkFileHashesFn = origCheckFile
			applyGitCleanupAndPatchFn = origApply
		})

		basePath := t.TempDir()
		getTaskSettingsFn = func(_ *sql.DB, _ int) (*models.TaskSettings, error) {
			return &models.TaskSettings{}, nil
		}
		checkImageTriggersFn = func(_ *sql.DB, _ *models.StepExec, _ *models.DockerVolumePoolConfig, _ *log.Logger) (bool, error) {
			return false, nil
		}
		checkContainerExistsFn = func(_ string) (bool, error) { return true, nil }
		checkVolumeExistsFn = func(_ string) (bool, error) { return true, nil }

		fileHashCalls := 0
		checkFileHashesFn = func(bp string, files map[string]string, _ *log.Logger) (bool, error) {
			fileHashCalls++
			if bp != basePath {
				t.Fatalf("expected basePath %s, got %s", basePath, bp)
			}
			if len(files) != 1 || files["solution1.patch"] != "oldhash" {
				t.Fatalf("unexpected files map: %+v", files)
			}
			return true, nil
		}
		applyGitCleanupAndPatchFn = func(string, string, string, string, string, string, *log.Logger) error {
			return nil
		}
		runCalls := 0
		runVolumePoolStepFn = func(_ *sql.DB, se *models.StepExec, _ *log.Logger) error {
			runCalls++
			if se.StepID != 9 {
				t.Fatalf("expected step ID 9, got %d", se.StepID)
			}
			return nil
		}

		stepExec := &models.StepExec{
			StepID:   9,
			TaskID:   42,
			BasePath: basePath,
			Settings: `{"docker_volume_pool":{"triggers":{"files":{"solution1.patch":"oldhash"}},"solutions":["solution1"]}}`,
		}

		if err := ProcessDockerVolumePoolStep(nil, stepExec, log.New(io.Discard, "", 0)); err != nil {
			t.Fatalf("expected no error for file hash change, got %v", err)
		}
		if fileHashCalls != 1 {
			t.Fatalf("expected checkFileHashesFn to be called once, got %d", fileHashCalls)
		}
		if runCalls != 1 {
			t.Fatalf("expected runVolumePoolStepFn to be called once, got %d", runCalls)
		}
	})

	// Test case for image ID change trigger
	t.Run("ImageIDChangeTrigger", func(t *testing.T) {
		origGet := getTaskSettingsFn
		origRun := runVolumePoolStepFn
		origCheckImg := checkImageTriggersFn
		origCheckContainer := checkContainerExistsFn
		origCheckVolume := checkVolumeExistsFn
		origCheckFile := checkFileHashesFn
		origApply := applyGitCleanupAndPatchFn
		t.Cleanup(func() {
			getTaskSettingsFn = origGet
			runVolumePoolStepFn = origRun
			checkImageTriggersFn = origCheckImg
			checkContainerExistsFn = origCheckContainer
			checkVolumeExistsFn = origCheckVolume
			checkFileHashesFn = origCheckFile
			applyGitCleanupAndPatchFn = origApply
		})

		getTaskSettingsFn = func(_ *sql.DB, _ int) (*models.TaskSettings, error) {
			return &models.TaskSettings{Docker: models.Docker{ImageTag: "test_image"}}, nil
		}
		checkImageTriggersFn = func(_ *sql.DB, _ *models.StepExec, _ *models.DockerVolumePoolConfig, _ *log.Logger) (bool, error) {
			return true, nil
		}
		checkContainerExistsFn = func(_ string) (bool, error) { return true, nil }
		checkVolumeExistsFn = func(_ string) (bool, error) { return true, nil }
		checkFileHashesFn = func(string, map[string]string, *log.Logger) (bool, error) { return false, nil }
		applyGitCleanupAndPatchFn = func(string, string, string, string, string, string, *log.Logger) error { return nil }

		runCalls := 0
		runVolumePoolStepFn = func(_ *sql.DB, se *models.StepExec, _ *log.Logger) error {
			runCalls++
			if se.StepID != 11 {
				t.Fatalf("expected step ID 11, got %d", se.StepID)
			}
			return nil
		}

		stepExec := &models.StepExec{
			StepID:   11,
			TaskID:   7,
			BasePath: t.TempDir(),
			Settings: `{"docker_volume_pool":{"triggers":{"image_id":"old_image_id","image_tag":"test_image"},"solutions":["solution1"],"force":false}}`,
		}

		if err := ProcessDockerVolumePoolStep(nil, stepExec, log.New(io.Discard, "", 0)); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if runCalls != 1 {
			t.Fatalf("expected runVolumePoolStepFn to be called once, got %d", runCalls)
		}
	})
}
