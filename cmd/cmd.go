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
	"github.com/PortNumber53/task-sync/internal/handlers"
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
		handlers.HandleStepOriginal(db)
	case "cleanup-rubric-shells":
		handlers.HandleStepCleanupRubricShells(db)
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
	handlers.HandleTaskEntry()
}

func HandleMigrate() {
	handlers.HandleMigrate()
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
