package cmd

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	helpPkg "github.com/PortNumber53/task-sync/help"
	"github.com/PortNumber53/task-sync/internal"
	"github.com/PortNumber53/task-sync/pkg/models"
)

func HandleRunSteps() {
	var logWriter io.Writer = os.Stdout
	internal.InitStepLogger(logWriter)
	models.InitStepLogger(logWriter)

	pgURL, err := internal.GetPgURLFromEnv()
	if err != nil {
		fmt.Printf("Database configuration error: %v\n", err)
		os.Exit(1)
	}

	db, err := sql.Open("postgres", pgURL)
	if err != nil {
		fmt.Printf("Database connection error: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	fmt.Println("Starting step processing...")
	if err := internal.ProcessSteps(db); err != nil {
		fmt.Printf("Error processing steps: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Step processing finished.")
}

func HandleStep() {
	if len(os.Args) < 3 {
		helpPkg.PrintStepHelp()
		os.Exit(1)
	}

	subcommand := os.Args[2]

	showHelp := false
	for i := 3; i < len(os.Args); i++ {
		if os.Args[i] == "--help" || os.Args[i] == "-h" {
			showHelp = true
			break
		}
	}

	if showHelp || subcommand == "--help" || subcommand == "-h" {
		switch subcommand {
		case "create":
			helpPkg.PrintStepCreateHelp()
		case "copy":
			helpPkg.PrintStepCopyHelp()
		case "list":
			helpPkg.PrintStepsListHelp()
		case "edit":
			helpPkg.PrintStepEditHelp()
		case "info":
			helpPkg.PrintStepInfoHelp()
		case "run":
			helpPkg.PrintStepRunIDHelp()
		case "golden":
			helpPkg.PrintStepGoldenHelp()
		case "original":
			helpPkg.PrintStepOriginalHelp()
		default:
			helpPkg.PrintStepHelp()
		}
		os.Exit(0)
	}

	pgURL, err := internal.GetPgURLFromEnv()
	if err != nil {
		fmt.Printf("Database configuration error: %v\n", err)
		os.Exit(1)
	}
	db, err := sql.Open("postgres", pgURL)
	if err != nil {
		fmt.Printf("Database connection error: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	switch subcommand {
	case "tree":
		// Usage: step tree [TASK_ID]
		taskID := 0
		if len(os.Args) > 3 {
			if id, err := strconv.Atoi(os.Args[3]); err == nil {
				taskID = id
			} else {
				fmt.Printf("Invalid task ID: %s\n", os.Args[3])
				os.Exit(1)
			}
		}
		if err := internal.TreeSteps(db, taskID); err != nil {
			fmt.Printf("Error displaying step tree: %v\n", err)
			os.Exit(1)
		}
	case "delete":
		HandleStepDelete(db)
	case "list":
		HandleStepList(db)
	case "create":
		HandleStepCreate(db)
	case "edit":
		HandleStepEdit(db)
	case "info":
		HandleStepInfo(db)
	case "copy":
		HandleStepCopy(db)
	case "run":
		HandleStepRunID(db)
	case "golden":
		HandleStepGolden(db)
	case "original":
		HandleStepOriginal(db)
	case "cleanup-rubric-shells":
		HandleStepCleanupRubricShells(db)
	default:
		fmt.Printf("Unknown step subcommand: %s\n", subcommand)
		helpPkg.PrintStepHelp()
		os.Exit(1)
	}
}

func HandleStepCreate(db *sql.DB) {
	var taskRef, title, settings string

	args := os.Args[3:]
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--task=") {
			taskRef = strings.TrimPrefix(arg, "--task=")
		} else if arg == "--task" && i+1 < len(args) {
			taskRef = args[i+1]
			i++
		} else if strings.HasPrefix(arg, "--title=") {
			title = strings.TrimPrefix(arg, "--title=")
		} else if arg == "--title" && i+1 < len(args) {
			title = args[i+1]
			i++
		} else if strings.HasPrefix(arg, "--settings=") {
			settings = strings.TrimPrefix(arg, "--settings=")
		} else if arg == "--settings" && i+1 < len(args) {
			settings = args[i+1]
			i++
		}
	}

	if taskRef == "" || title == "" || settings == "" {
		fmt.Println("Error: --task, --title, and --settings are required")
		helpPkg.PrintStepCreateHelp()
		os.Exit(1)
	}

	// Validate that settings is a valid JSON
	var js json.RawMessage
	if err := json.Unmarshal([]byte(settings), &js); err != nil {
		fmt.Printf("Error: --settings value is not a valid JSON string: %v\n", err)
		os.Exit(1)
	}

	stepID, err := internal.CreateStep(db, taskRef, title, settings)
	if err != nil {
		fmt.Printf("Error creating step: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Step created with ID: %d\n", stepID)
}

func HandleStepCopy(db *sql.DB) {
	var stepID, toTaskID int
	var err error

	for i := 3; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--id":
			if i+1 >= len(os.Args) {
				fmt.Println("Error: --id requires a value")
				helpPkg.PrintStepCopyHelp()
				os.Exit(1)
			}
			stepID, err = strconv.Atoi(os.Args[i+1])
			if err != nil {
				fmt.Printf("Error: invalid step ID '%s'\n", os.Args[i+1])
				helpPkg.PrintStepCopyHelp()
				os.Exit(1)
			}
			i++
		case "--to-task-id":
			if i+1 >= len(os.Args) {
				fmt.Println("Error: --to-task-id requires a value")
				helpPkg.PrintStepCopyHelp()
				os.Exit(1)
			}
			toTaskID, err = strconv.Atoi(os.Args[i+1])
			if err != nil {
				fmt.Printf("Error: invalid task ID '%s'\n", os.Args[i+1])
				helpPkg.PrintStepCopyHelp()
				os.Exit(1)
			}
			i++
		}
	}

	if stepID <= 0 || toTaskID <= 0 {
		fmt.Println("Error: --id and --to-task-id are required and must be positive integers")
		helpPkg.PrintStepCopyHelp()
		os.Exit(1)
	}

	newStepID, err := internal.CopyStep(db, stepID, toTaskID)
	if err != nil {
		fmt.Printf("Error copying step: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Step %d copied to task %d as new step %d.\n", stepID, toTaskID, newStepID)
}

func HandleTask() {
	if len(os.Args) < 3 {
		helpPkg.PrintTaskHelp()
		os.Exit(1)
	}

	subcommand := os.Args[2]

	showHelp := false
	for i := 3; i < len(os.Args); i++ {
		if os.Args[i] == "--help" || os.Args[i] == "-h" {
			showHelp = true
			break
		}
	}

	if showHelp || subcommand == "--help" || subcommand == "-h" {
		switch subcommand {
		case "create":
			helpPkg.PrintTaskCreateHelp()
		case "delete":
			helpPkg.PrintTaskDeleteHelp()
		case "edit":
			helpPkg.PrintTaskEditHelp()
		case "list":
			helpPkg.PrintTasksListHelp()
		case "enable":
			helpPkg.PrintTaskEnableHelp()
		case "disable":
			helpPkg.PrintTaskDisableHelp()
		default:
			helpPkg.PrintTaskHelp()
		}
		os.Exit(0)
	}

	switch subcommand {
	case "delete":
		HandleTaskDelete()
	case "info":
		HandleTaskInfo()
	case "create":
		HandleTaskCreate()
	case "edit":
		pgURL, err := internal.GetPgURLFromEnv()
		if err != nil {
			fmt.Printf("Database configuration error: %v\n", err)
			os.Exit(1)
		}
		db, err := sql.Open("postgres", pgURL)
		if err != nil {
			fmt.Printf("Database connection error: %v\n", err)
			os.Exit(1)
		}
		defer db.Close()
		HandleTaskEdit(db)
	case "list":
		HandleTaskList()
	case "enable":
		pgURL, err := internal.GetPgURLFromEnv()
		if err != nil {
			fmt.Printf("Database configuration error: %v\n", err)
			os.Exit(1)
		}
		db, err := sql.Open("postgres", pgURL)
		if err != nil {
			fmt.Printf("Database connection error: %v\n", err)
			os.Exit(1)
		}
		defer db.Close()
		HandleTaskEnable(db)
	case "disable":
		pgURL, err := internal.GetPgURLFromEnv()
		if err != nil {
			fmt.Printf("Database configuration error: %v\n", err)
			os.Exit(1)
		}
		db, err := sql.Open("postgres", pgURL)
		if err != nil {
			fmt.Printf("Database connection error: %v\n", err)
			os.Exit(1)
		}
		defer db.Close()
		HandleTaskDisable(db)
	case "run":
		pgURL, err := internal.GetPgURLFromEnv()
		if err != nil {
			fmt.Printf("Database configuration error: %v\n", err)
			os.Exit(1)
		}
		db, err := sql.Open("postgres", pgURL)
		if err != nil {
			fmt.Printf("Database connection error: %v\n", err)
			os.Exit(1)
		}
		defer db.Close()
		HandleTaskRunID(db)
	case "golden":
		pgURL, err := internal.GetPgURLFromEnv()
		if err != nil {
			fmt.Printf("Database configuration error: %v\n", err)
			os.Exit(1)
		}
		db, err := sql.Open("postgres", pgURL)
		if err != nil {
			fmt.Printf("Database connection error: %v\n", err)
			os.Exit(1)
		}
		defer db.Close()
		HandleTaskGolden(db)
	case "reset-containers":
		pgURL, err := internal.GetPgURLFromEnv()
		if err != nil {
			fmt.Printf("Database configuration error: %v\n", err)
			os.Exit(1)
		}
		db, err := sql.Open("postgres", pgURL)
		if err != nil {
			fmt.Printf("Database connection error: %v\n", err)
			os.Exit(1)
		}
		defer db.Close()
		HandleTaskResetContainers(db)
	default:
		fmt.Printf("Unknown task subcommand: %s\n", subcommand)
		helpPkg.PrintTaskHelp()
		os.Exit(1)
	}
}

func HandleTaskDelete() {
	if len(os.Args) < 4 {
		fmt.Println("Error: delete subcommand requires a task ID.")
		helpPkg.PrintTaskHelp()
		os.Exit(1)
	}
	taskID, err := strconv.Atoi(os.Args[3])
	if err != nil {
		fmt.Printf("Error: invalid task ID '%s'. Must be an integer.\n", os.Args[3])
		os.Exit(1)
	}

	if err := internal.DeleteTask(taskID); err != nil {
		fmt.Printf("Error deleting task: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Task %d deleted successfully.\n", taskID)
}

func HandleTaskInfo() {
	if len(os.Args) < 4 {
		fmt.Println("Error: info subcommand requires a task ID.")
		helpPkg.PrintTaskHelp()
		os.Exit(1)
	}
	taskID, err := strconv.Atoi(os.Args[3])
	if err != nil {
		fmt.Printf("Error: invalid task ID '%s'. Must be an integer.\n", os.Args[3])
		os.Exit(1)
	}

	info, err := internal.GetTaskInfo(taskID)
	if err != nil {
		fmt.Printf("Error getting task info: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("ID: %d\nName: %s\nStatus: %s\n", info.ID, info.Name, info.Status)
	if info.LocalPath != nil {
		fmt.Printf("Local Path: %s\n", *info.LocalPath)
	}
	fmt.Printf("Created At: %s\nUpdated At: %s\n", info.CreatedAt, info.UpdatedAt)
	if info.Settings.Valid {
		fmt.Printf("Settings: %s\n", info.Settings.String)
	}
}

func HandleTaskCreate() {
	var name, status, localPath string
	for i := 3; i < len(os.Args); i++ {
		arg := os.Args[i]
		if strings.HasPrefix(arg, "--name=") {
			name = strings.TrimPrefix(arg, "--name=")
		} else if arg == "--name" && i+1 < len(os.Args) {
			name = os.Args[i+1]
			i++
		} else if strings.HasPrefix(arg, "--status=") {
			status = strings.TrimPrefix(arg, "--status=")
		} else if arg == "--status" && i+1 < len(os.Args) {
			status = os.Args[i+1]
			i++
		} else if strings.HasPrefix(arg, "--local_path=") {
			localPath = strings.TrimPrefix(arg, "--local_path=")
		} else if arg == "--local_path" && i+1 < len(os.Args) {
			localPath = os.Args[i+1]
			i++
		}
	}

	if name == "" {
		fmt.Println("Error: --name is required.")
		helpPkg.PrintTaskCreateHelp()
		os.Exit(1)
	}
	if status == "" {
		status = "pending" // Default status
	}

	if err := internal.CreateTask(name, status, localPath); err != nil {
		fmt.Printf("Error creating task: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Task created successfully.\n")
}

func HandleTaskEdit(db *sql.DB) {
	if len(os.Args) < 4 {
		helpPkg.PrintTaskEditHelp()
		os.Exit(1)
	}
	taskID, err := strconv.Atoi(os.Args[3])
	if err != nil {
		fmt.Printf("Error: invalid task ID '%s'.\n", os.Args[3])
		helpPkg.PrintTaskEditHelp()
		os.Exit(1)
	}

	setOps := make(map[string]string)
	var unsetOps []string
	for i := 4; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--set":
			if i+1 >= len(os.Args) {
				fmt.Println("Error: --set requires a key=value argument")
				helpPkg.PrintTaskEditHelp()
				os.Exit(1)
			}
			kv := strings.SplitN(os.Args[i+1], "=", 2)
			if len(kv) != 2 {
				fmt.Printf("Error: invalid format for --set, expected key=value, got '%s'\n", os.Args[i+1])
				helpPkg.PrintTaskEditHelp()
				os.Exit(1)
			}
			setOps[kv[0]] = kv[1]
			i++
		case "--unset":
			if i+1 >= len(os.Args) {
				fmt.Println("Error: --unset requires a path argument")
				helpPkg.PrintTaskEditHelp()
				os.Exit(1)
			}
			unsetOps = append(unsetOps, os.Args[i+1])
			i++
		}
	}

	if len(setOps) == 0 && len(unsetOps) == 0 {
		fmt.Println("Error: at least one --set or --unset flag is required.")
		helpPkg.PrintTaskEditHelp()
		os.Exit(1)
	}

	if err := internal.EditTaskFlexible(db, taskID, setOps, unsetOps); err != nil {
		fmt.Printf("Error editing task: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Task %d updated successfully.\n", taskID)
}

func HandleTaskList() {
	if err := internal.ListTasks(); err != nil {
		fmt.Printf("Error listing tasks: %v\n", err)
		os.Exit(1)
	}
}

func HandleTaskEnable(db *sql.DB) {
	if len(os.Args) < 4 {
		fmt.Println("Error: enable subcommand requires a task ID.")
		helpPkg.PrintTaskHelp()
		os.Exit(1)
	}
	taskID, err := strconv.Atoi(os.Args[3])
	if err != nil {
		fmt.Printf("Error: invalid task ID '%s'. Must be an integer.\n", os.Args[3])
		exitWithHelp()
	}

	if err := internal.SetTaskStatus(db, taskID, "active"); err != nil {
		fmt.Printf("Error enabling task: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Task %d enabled successfully.\n", taskID)
}

func HandleTaskDisable(db *sql.DB) {
	if len(os.Args) < 4 {
		fmt.Println("Error: disable subcommand requires a task ID.")
		helpPkg.PrintTaskHelp()
		os.Exit(1)
	}
	taskID, err := strconv.Atoi(os.Args[3])
	if err != nil {
		fmt.Printf("Error: invalid task ID '%s'. Must be an integer.\n", os.Args[3])
		exitWithHelp()
	}

	if err := internal.SetTaskStatus(db, taskID, "disabled"); err != nil {
		fmt.Printf("Error disabling task: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Task %d disabled successfully.\n", taskID)
}

func exitWithHelp() {
	helpPkg.PrintTaskHelp()
	os.Exit(1)
}

// HandleTaskGolden runs the golden workflow for a given task ID.
func HandleTaskGolden(db *sql.DB) {
	if len(os.Args) < 4 {
		fmt.Println("Error: golden subcommand requires a task ID.")
		helpPkg.PrintTaskHelp()
		os.Exit(1)
	}
	taskID, err := strconv.Atoi(os.Args[3])
	if err != nil {
		fmt.Printf("Error: invalid task ID '%s'. Must be an integer.\n", os.Args[3])
		os.Exit(1)
	}

	if err := internal.RunTaskGolden(db, taskID); err != nil {
		fmt.Printf("Error running task golden for task %d: %v\n", taskID, err)
		os.Exit(1)
	}
	fmt.Printf("Task %d golden execution finished successfully.\n", taskID)
}

func HandleTaskResetContainers(db *sql.DB) {
	if len(os.Args) < 4 {
		fmt.Println("Error: reset-containers requires a task ID.")
		helpPkg.PrintTaskHelp()
		os.Exit(1)
	}
	taskID, err := strconv.Atoi(os.Args[3])
	if err != nil {
		fmt.Printf("Error: invalid task ID '%s'. Must be an integer.\n", os.Args[3])
		os.Exit(1)
	}

	if err := internal.ResetTaskContainers(db, taskID); err != nil {
		fmt.Printf("Error resetting containers for task %d: %v\n", taskID, err)
		os.Exit(1)
	}
	fmt.Printf("Task %d containers and assignments reset successfully.\n", taskID)
}

func HandleMigrate() {
	if len(os.Args) < 3 {
		helpPkg.PrintMigrateHelp()
		os.Exit(1)
	}

	subcommand := os.Args[2]

	var err error
	switch subcommand {
	case "up":
		err = internal.RunMigrate("up")
	case "down":
		// Check for --help or -h after 'down'
		for i := 3; i < len(os.Args); i++ {
			if os.Args[i] == "--help" || os.Args[i] == "-h" {
				helpPkg.PrintMigrateDownHelp()
				os.Exit(0)
			}
		}
		// Parse --step and --yes flags
		yesFlag := false
		// stepCount := 0 // Uncomment when partial downgrade is implemented
		for i := 3; i < len(os.Args); i++ {
			if os.Args[i] == "--yes" {
				yesFlag = true
			}
			// else if os.Args[i] == "--step" && i+1 < len(os.Args) {
			// 	if n, err := strconv.Atoi(os.Args[i+1]); err == nil {
			// 		stepCount = n
			// 		i++
			// 	}
			// }
		}
		if !yesFlag {
			fmt.Print("Are you sure you want to downgrade the database? Type \"yes\" to continue: ")
			var resp string
			fmt.Scanln(&resp)
			if resp != "yes" {
				fmt.Println("Aborted.")
				os.Exit(1)
			}
		}
		// TODO: use stepCount in migration logic
		err = internal.RunMigrate("down")
	case "reset":
		err = internal.RunMigrateReset()
	case "status":
		err = internal.RunMigrateStatus()
	case "force":
		if len(os.Args) < 4 {
			fmt.Println("Usage: task-sync migrate force <version>")
			os.Exit(1)
		}
		version, convErr := strconv.Atoi(os.Args[3])
		if convErr != nil {
			fmt.Printf("Invalid version: %s\n", os.Args[3])
			os.Exit(1)
		}
		err = internal.RunMigrateForce(version)
	default:
		fmt.Printf("Unknown migrate subcommand: %s\n", subcommand)
		helpPkg.PrintMigrateHelp()
		os.Exit(1)
	}

	if err != nil {
		fmt.Printf("Error running migration command '%s': %v\n", subcommand, err)
		os.Exit(1)
	}
}

func HandleStepCleanupRubricShells(db *sql.DB) {
	if len(os.Args) < 4 {
		fmt.Println("Error: cleanup-rubric-shells subcommand requires a parent step ID.")
		// TODO: Add help printout
		os.Exit(1)
	}

	parentStepIDStr := os.Args[3]
	parentStepID, err := strconv.Atoi(parentStepIDStr)
	if err != nil {
		fmt.Printf("Error: invalid parent step ID '%s'. Must be an integer.\n", parentStepIDStr)
		os.Exit(1)
	}

	fmt.Printf("Cleaning up old rubric shells generated by step ID %d...\n", parentStepID)
	if err := internal.CleanupOldRubricShells(db, parentStepID); err != nil {
		fmt.Printf("Error cleaning up old rubric shells: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Cleanup finished successfully.")
}

func HandleStepRunID(db *sql.DB) {
	if len(os.Args) < 4 {
		fmt.Println("Error: run subcommand requires a step ID.")
		helpPkg.PrintStepRunIDHelp()
		os.Exit(1)
	}

	stepIDStr := os.Args[3]
	stepID, err := strconv.Atoi(stepIDStr)
	if err != nil {
		fmt.Printf("Error: invalid step ID '%s'. Must be an integer.\n", stepIDStr)
		os.Exit(1)
	}

	// Parse flags after ID
	force := false
	golden := false
	original := false
	for i := 4; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--force":
			force = true
		case "--golden":
			golden = true
		case "--original":
			original = true
		}
	}

	fmt.Printf("Running step ID %d...\n", stepID)
	if err := internal.ProcessSpecificStep(db, stepID, force, golden, original); err != nil {
		fmt.Printf("Error processing step: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Step processed successfully.")
}

// HandleStepGolden runs a specific rubric_shell step ID in Golden-only mode.
// Usage: task-sync step golden <STEP_ID> [--force]
func HandleStepGolden(db *sql.DB) {
	if len(os.Args) < 4 {
		fmt.Println("Error: golden subcommand requires a step ID.")
		helpPkg.PrintStepGoldenHelp()
		os.Exit(1)
	}

	stepIDStr := os.Args[3]
	stepID, err := strconv.Atoi(stepIDStr)
	if err != nil {
		fmt.Printf("Error: invalid step ID '%s'. Must be an integer.\n", stepIDStr)
		os.Exit(1)
	}

	// Parse optional flags after ID
	force := false
	for i := 4; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--force":
			force = true
		case "-h", "--help":
			helpPkg.PrintStepGoldenHelp()
			os.Exit(0)
		}
	}

	// Ensure loggers are initialized like other step handlers
	var logWriter io.Writer = os.Stdout
	internal.InitStepLogger(logWriter)
	models.InitStepLogger(logWriter)

	// Restrict rubric_shell processor to Golden-only assignments for this invocation
	restore := internal.SetRubricRunModeForCLI("golden-only")
	defer restore()

	fmt.Printf("Running step ID %d in Golden-only mode...\n", stepID)
	if err := internal.ProcessSpecificStep(db, stepID, force, true /*golden*/, false /*original*/); err != nil {
		fmt.Printf("Error processing step: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Step (Golden-only) processed successfully.")
}

// HandleStepOriginal runs a specific rubric_shell step ID in Original-only mode.
// Usage: task-sync step original <STEP_ID> [--force]
func HandleStepOriginal(db *sql.DB) {
	if len(os.Args) < 4 {
		fmt.Println("Error: original subcommand requires a step ID.")
		helpPkg.PrintStepOriginalHelp()
		os.Exit(1)
	}

	stepIDStr := os.Args[3]
	stepID, err := strconv.Atoi(stepIDStr)
	if err != nil {
		fmt.Printf("Error: invalid step ID '%s'. Must be an integer.\n", stepIDStr)
		os.Exit(1)
	}

	// Parse optional flags after ID
	force := false
	for i := 4; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--force":
			force = true
		case "-h", "--help":
			helpPkg.PrintStepOriginalHelp()
			os.Exit(0)
		}
	}

	// Ensure loggers are initialized like other step handlers
	var logWriter io.Writer = os.Stdout
	internal.InitStepLogger(logWriter)
	models.InitStepLogger(logWriter)

	// Restrict rubric_shell processor to Original-only assignments for this invocation
	restore := internal.SetRubricRunModeForCLI("original-only")
	defer restore()

	fmt.Printf("Running step ID %d in Original-only mode...\n", stepID)
	if err := internal.ProcessSpecificStep(db, stepID, force, false /*golden*/, true /*original*/); err != nil {
		fmt.Printf("Error processing step: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Step (Original-only) processed successfully.")
}
