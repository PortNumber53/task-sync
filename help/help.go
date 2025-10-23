package help

import "fmt"

// PrintMainHelp prints the main help message for the task-sync CLI
func PrintMainHelp() {
	helpText := `task-sync - A CLI tool for managing tasks and steps

Usage:
  task-sync [command]

Available Commands:
  migrate    Manage database migrations
  task       Manage tasks
  step       Manage steps
  shell      Run commands inside managed containers
  serve      Start the API server
  help       Show this help message

Use "task-sync [command] --help" for more information about a command.
`
	fmt.Println(helpText)
}

// PrintShellHelp prints help for the shell command
func PrintShellHelp() {
	helpText := `Run a command inside a managed container via the shell broker.

Usage:
  task-sync shell CONTAINER COMMAND [ARGS...]

Arguments:
  CONTAINER    Name of the docker container to target (e.g. original, golden, solution1)
  COMMAND      Command to run inside the container (with optional arguments)

Examples:
  task-sync shell solution1 ls -la
  task-sync shell original git status`
	fmt.Println(helpText)
}

// PrintStepOriginalHelp prints help for the step original command
func PrintStepOriginalHelp() {
	helpText := `Run a specific rubric_shell step in Original-only mode.

Usage:
  task-sync step original STEP_ID [--force]

Arguments:
  STEP_ID    ID of the rubric_shell step to run

Options:
  --force    Force run even if hashes indicate up-to-date
  -h, --help Show this help message and exit

Examples:
  # Run rubric_shell step 42 against the Original container only
  task-sync step original 42

  # Force re-run, ignoring up-to-date checks
  task-sync step original 42 --force`
	fmt.Println(helpText)
}

// PrintMigrateHelp prints help for the migrate command
func PrintMigrateHelp() {
	helpText := `Manage database migrations.

Usage:
  task-sync migrate [command]

Available Commands:
  up        Apply all up migrations
  down      Downgrade (revert) migrations. Use --step for partial, confirmation required.
  status    Show current migration status
  reset     Reset database by applying all down then all up migrations

Examples:
  # Apply all pending migrations
  task-sync migrate up

  # Downgrade the last migration (safe)
  task-sync migrate down --step 1

  # Downgrade all migrations (dangerous!)
  task-sync migrate down

  # Show migration status
  task-sync migrate status

  # Reset the database
  task-sync migrate reset

For details on 'down', run: task-sync migrate down --help`
	fmt.Println(helpText)
}

// PrintTaskCreateHelp prints help for the task create command
func PrintTaskCreateHelp() {
	helpText := `Create a new task.

Usage:
  task-sync task create --name NAME [--status STATUS] [--local_path PATH]

Required Flags:
  --name string    Name of the task

Options:
  --status string     Status of the task (default: "pending")
  --local_path string Local filesystem path for the task
  -h, --help          Show this help message and exit

Examples:
  # Create a new task with default status
  task-sync task create --name "My Task"

  # Create a task with a specific status and local path
  task-sync task create --name "Build Project" --status active --local_path "/path/to/project"`
	fmt.Println(helpText)
}

// PrintStepCreateHelp prints help for the step create command
func PrintStepCreateHelp() {
	helpText := `Create a new step for a task.

Usage:
  task-sync step create --task TASK_REF --title TITLE --settings JSON

Required Flags:
  --task string    Task ID or name to attach the step to
  --title string   Title of the step
  --settings JSON  JSON string containing step settings

Options:
  -h, --help  Show this help message and exit

Examples:
  # Create a step for task with ID 1
  task-sync step create --task 1 --title "Build" --settings '{"command":"npm build"}'

  # Create a step for task by name
  task-sync step create --task "My Task" --title "Test" --settings '{"command":"npm test"}'

  # Show this help message
  task-sync step create --help`
	fmt.Println(helpText)
}

// PrintStepInfoHelp prints help for the step info command
func PrintStepInfoHelp() {
	helpText := `Show detailed information about a specific step.

Usage:
  task-sync step info STEP_ID

Arguments:
  STEP_ID    ID of the step to show information about

Examples:
  # Show information about step with ID 5
  task-sync step info 5

  # Show this help message
  task-sync step info --help`
	fmt.Println(helpText)
}

// PrintStepCopyHelp prints help for the step copy command
func PrintStepCopyHelp() {
	helpText := `Copy a step to a different task.

Usage:
  task-sync step copy --id STEP_ID --to-task-id TASK_ID

Required Flags:
  --id int         ID of the step to copy
  --to-task-id int ID of the target task

Options:
  -h, --help    Show this help message and exit

Examples:
  # Copy step with ID 5 to task with ID 3
  task-sync step copy --id 5 --to-task-id 3

  # Show this help message
  task-sync step copy --help`
	fmt.Println(helpText)
}

// PrintStepEditHelp prints help for the step edit command
func PrintStepEditHelp() {
	helpText := `Edit a step's settings.

Usage:
  task-sync step edit STEP_ID (--set KEY=VALUE [--set KEY2=VALUE2 ...] | --remove-key KEY)

Arguments:
  STEP_ID    ID of the step to edit

Options:
  --set KEY=VALUE         Set a value in the step's settings using dot notation.
                          This can be used multiple times.
  --remove-key KEY        Remove a top-level key from the step's settings.
                          Cannot be used with --set.
  -h, --help              Show this help message and exit

Examples:
  # Update the image tag for a docker_run step
  task-sync step edit 9 --set docker_run.image_tag='ansible-inventory'

  # Set multiple values at once
  task-sync step edit 9 --set docker_run.image_tag='new-image' --set docker_run.container_name='my-container'

  # Set a nested value
  task-sync step edit 9 --set 'docker_run.environment.DEBUG=true'

  # Set a JSON value (use single quotes around the value)
  task-sync step edit 9 --set docker_run.ports='["8080:80"]'

  # Remove the 'docker_build' key from step 9's settings
  task-sync step edit 9 --remove-key docker_build

  # Show this help message
  task-sync step edit --help`
	fmt.Println(helpText)
}

// PrintStepHelp prints help for the root step command
func PrintStepHelp() {
	helpText := `Manage steps in the task system.

Usage:
  task-sync step <command> [flags]

Available Commands:
  copy       Copy a step to another task
  create     Create a new step
  delete     Delete a step by ID
  edit       Edit a step's settings
  info       Show detailed information about a step
  list       List all steps
  run        Run a specific step by ID
  golden     Run a specific rubric_shell step in Golden-only mode
  original   Run a specific rubric_shell step in Original-only mode

Use "task-sync step <command> --help" for more information about a command.
`
	fmt.Println(helpText)
}

// PrintStepsListHelp prints help for the step list command
func PrintStepsListHelp() {
	helpText := `List all steps in the task system.

Usage:
  task-sync step list [flags]

Flags:
  --full    Show additional details including step settings
  -h, --help  Show this help message and exit

Examples:
  # List all steps
  task-sync step list

  # Show all steps with full details
  task-sync step list --full`
	fmt.Println(helpText)
}

// PrintTaskDeleteHelp prints help for the task delete command
func PrintTaskDeleteHelp() {
	helpText := `Delete a task and all its associated steps.

Usage:
  task-sync task delete --id TASK_ID

Required Flags:
  --id int  ID of the task to delete
  -h, --help  Show this help message and exit

Examples:
  # Delete task with ID 1
  task-sync task delete --id 1

  # Show this help message
  task-sync task delete --help`
	fmt.Println(helpText)
}

// PrintStepGoldenHelp prints help for the step golden command
func PrintStepGoldenHelp() {
	helpText := `Run a specific rubric_shell step in Golden-only mode.

Usage:
  task-sync step golden STEP_ID [--force]

Arguments:
  STEP_ID    ID of the rubric_shell step to run

Options:
  --force    Force run even if hashes indicate up-to-date
  -h, --help Show this help message and exit

Examples:
  # Run rubric_shell step 42 against the Golden container only
  task-sync step golden 42

  # Force re-run, ignoring up-to-date checks
  task-sync step golden 42 --force`
	fmt.Println(helpText)
}

// PrintTaskEditHelp prints help for the task edit command
func PrintTaskEditHelp() {
	helpText := `Edit a task's details.

Usage:
  task-sync task edit TASK_ID [--set KEY=JSON]... [--unset KEY]...

Arguments:
  TASK_ID    ID of the task to edit

Options:
  --set KEY=JSON     Set a field on the task. Value is parsed as JSON if valid (numbers, arrays, objects, booleans). Otherwise stored as a string. Can be used multiple times.
  --unset KEY        Unset/remove a field. For JSON settings, removes the key (supports dot paths). For core fields, only 'local_path' may be unset (sets NULL).
  -h, --help         Show this help message and exit

Notes:
  - Core fields: name, status, local_path. You may set any of them. You may NOT unset 'name' or 'status'. Unsetting 'local_path' sets it to NULL.
  - JSON settings: Use dot paths to edit nested keys inside the settings JSON (e.g., docker.image_tag, rubric_set.some_id).
  - JSON examples: Strings must be valid JSON when using complex/nested values (quote them accordingly).

Examples:
  # Rename task 123 (core field)
  task-sync task edit 123 --set name="My New Task Name"

  # Update status and local path for task 45 (core fields)
  task-sync task edit 45 --set status=active --set local_path=/path/to/new/location

  # Unset local_path (sets it to NULL)
  task-sync task edit 45 --unset local_path

  # Set nested JSON fields in settings via dot paths
  task-sync task edit 45 --set docker.image_tag="testing_image" \
                         --set platform="linux/amd64"

  # Provide complex JSON values (arrays/objects) for settings
  task-sync task edit 45 --set docker.run_args='["--rm","--network none"]' \
                         --set docker.env='{"NODE_ENV":"production","DEBUG":false}'

  # Remove nested JSON keys from settings
  task-sync task edit 45 --unset docker.env.DEBUG --unset rubric_set.some_uuid

  # Show this help message
  task-sync task edit --help`
	fmt.Println(helpText)
}

// PrintTaskHelp prints help for the root task command
func PrintTaskHelp() {
	helpText := `Manage tasks in the task system.

Usage:
  task-sync task <command> [flags]

Available Commands:
  create     Create a new task
  delete     Delete a task
  edit       Edit a task's details
  info       Show detailed information about a task
  list       List all tasks
  run        Run all steps for a specific task
  golden     Run rubric_shell steps for a task against the Golden container only
  original   Run rubric_shell steps for a task against the Original baseline only
  enable     Enable a task (status=active)
  disable    Disable a task (status=disabled)

Use "task-sync task <command> --help" for more information about a command.
`
	fmt.Println(helpText)
}

func PrintTaskEnableHelp() {
	helpText := `Enable a task (status=active).

Usage:
  task-sync task enable TASK_ID

Arguments:
  TASK_ID    ID of the task to enable
  -h, --help Show this help message and exit

Examples:
  # Enable task with ID 1
  task-sync task enable 1

  # Show this help message
  task-sync task enable --help`
	fmt.Println(helpText)
}

func PrintMigrateDownHelp() {
	helpText := `Downgrade (revert) database migrations.

Usage:
  task-sync migrate down [--step N]

Options:
  --step N   Number of migrations to revert (default: all, confirmation required)
  -h, --help Show this help message and exit

Examples:
  # Revert the most recent migration
  task-sync migrate down --step 1

  # Revert all migrations (confirmation required)
  task-sync migrate down`
	fmt.Println(helpText)
}

func PrintStepRunIDHelp() {
	helpText := `Run a specific step by ID.

Usage:
  task-sync step run STEP_ID [--force] [--golden] [--original]

Arguments:
  STEP_ID    ID of the step to run

Options:
  --force    Force run even if hashes indicate up-to-date
  --golden   Run only the Golden assignment for rubric_shell steps
  --original Run only the Original assignment for rubric_shell steps
  -h, --help Show this help message and exit`
	fmt.Println(helpText)
}

func PrintTasksListHelp() {
	helpText := `List all tasks in the system.

Usage:
  task-sync task list

Options:
  -h, --help Show this help message and exit

Examples:
  # List all tasks
  task-sync task list

  # Show this help message
  task-sync task list --help`
	fmt.Println(helpText)
}

func PrintTaskDisableHelp() {
	helpText := `Disable a task by setting its status to 'disabled'.

Usage:
  task-sync task disable TASK_ID

Arguments:
  TASK_ID    ID of the task to disable

Examples:
  # Disable task with ID 5
  task-sync task disable 5

  # Show this help message
  task-sync task disable --help`
	fmt.Println(helpText)
}

func PrintTaskRunIDHelp() {
	helpText := `Run all steps for a specific task.

Usage:
  task-sync task run TASK_ID [--golden] [--original]

Arguments:
  TASK_ID    ID of the task to run

Options:
  --golden   Run rubric_shell steps in Golden mode only (in addition to default solutions)
  --original Run rubric_shell steps in Original mode only (in addition to default solutions)
  -h, --help Show this help message and exit`
	fmt.Println(helpText)
}
