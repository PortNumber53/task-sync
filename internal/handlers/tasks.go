package handlers

import (
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"strings"

	helpPkg "github.com/PortNumber53/task-sync/help"
	"github.com/PortNumber53/task-sync/internal"
)

// HandleTaskEntry dispatches task subcommands (create, delete, edit, list, enable, disable, etc).
func HandleTaskEntry() {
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
		db := mustOpenDB()
		defer db.Close()
		HandleTaskEdit(db)
	case "list":
		HandleTaskList()
	case "enable":
		db := mustOpenDB()
		defer db.Close()
		HandleTaskEnable(db)
	case "disable":
		db := mustOpenDB()
		defer db.Close()
		HandleTaskDisable(db)
	case "run":
		db := mustOpenDB()
		defer db.Close()
		HandleTaskRun(db)
	case "golden":
		db := mustOpenDB()
		defer db.Close()
		HandleTaskGolden(db)
	case "original":
		db := mustOpenDB()
		defer db.Close()
		HandleTaskOriginal(db)
	case "reset-containers":
		db := mustOpenDB()
		defer db.Close()
		HandleTaskResetContainers(db)
	default:
		fmt.Printf("Unknown task subcommand: %s\n", subcommand)
		helpPkg.PrintTaskHelp()
		os.Exit(1)
	}
}

// HandleTaskDelete deletes a task by ID.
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

// HandleTaskInfo prints details for a task by ID.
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

// HandleTaskCreate creates a new task.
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
		status = "pending"
	}

	if err := internal.CreateTask(name, status, localPath); err != nil {
		fmt.Printf("Error creating task: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Task created successfully.\n")
}

// HandleTaskEdit edits task properties.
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

// HandleTaskList lists all tasks.
func HandleTaskList() {
	if err := internal.ListTasks(); err != nil {
		fmt.Printf("Error listing tasks: %v\n", err)
		os.Exit(1)
	}
}

// HandleTaskEnable sets task status to active.
func HandleTaskEnable(db *sql.DB) {
	taskID := parseTaskID("enable subcommand requires a task ID.")
	if err := internal.SetTaskStatus(db, taskID, "active"); err != nil {
		fmt.Printf("Error enabling task: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Task %d enabled successfully.\n", taskID)
}

// HandleTaskDisable sets task status to disabled.
func HandleTaskDisable(db *sql.DB) {
	taskID := parseTaskID("disable subcommand requires a task ID.")
	if err := internal.SetTaskStatus(db, taskID, "disabled"); err != nil {
		fmt.Printf("Error disabling task: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Task %d disabled successfully.\n", taskID)
}

// HandleTaskRun runs all steps for a specific task.
func HandleTaskRun(db *sql.DB) {
	taskID := parseTaskID("run subcommand requires a task ID.")
	fmt.Printf("Running task %d...\n", taskID)
	if err := internal.ProcessStepsForTask(db, taskID, false, false); err != nil {
		fmt.Printf("Error running task %d: %v\n", taskID, err)
		os.Exit(1)
	}
	fmt.Printf("Task %d run completed successfully.\n", taskID)
}

// HandleTaskGolden runs the golden workflow for a task.
func HandleTaskGolden(db *sql.DB) {
	taskID := parseTaskID("golden subcommand requires a task ID.")
	if err := internal.RunTaskGolden(db, taskID); err != nil {
		fmt.Printf("Error running task golden for task %d: %v\n", taskID, err)
		os.Exit(1)
	}
	fmt.Printf("Task %d golden execution finished successfully.\n", taskID)
}

// HandleTaskOriginal runs the original workflow for a task.
func HandleTaskOriginal(db *sql.DB) {
	taskID := parseTaskID("original subcommand requires a task ID.")
	if err := internal.RunTaskOriginal(db, taskID); err != nil {
		fmt.Printf("Error running task original for task %d: %v\n", taskID, err)
		os.Exit(1)
	}
	fmt.Printf("Task %d original execution finished successfully.\n", taskID)
}

// HandleTaskResetContainers resets containers and assignments for a task.
func HandleTaskResetContainers(db *sql.DB) {
	taskID := parseTaskID("reset-containers requires a task ID.")
	if err := internal.ResetTaskContainers(db, taskID); err != nil {
		fmt.Printf("Error resetting containers for task %d: %v\n", taskID, err)
		os.Exit(1)
	}
	fmt.Printf("Task %d containers and assignments reset successfully.\n", taskID)
}

func parseTaskID(errorMessage string) int {
	if len(os.Args) < 4 {
		fmt.Println("Error:", errorMessage)
		helpPkg.PrintTaskHelp()
		os.Exit(1)
	}
	taskID, err := strconv.Atoi(os.Args[3])
	if err != nil {
		fmt.Printf("Error: invalid task ID '%s'. Must be an integer.\n", os.Args[3])
		helpPkg.PrintTaskHelp()
		os.Exit(1)
	}
	return taskID
}

func mustOpenDB() *sql.DB {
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
	return db
}
