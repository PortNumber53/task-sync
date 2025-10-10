package handlers

import (
	"fmt"
	"os"
	"strconv"

	helpPkg "github.com/PortNumber53/task-sync/help"
	"github.com/PortNumber53/task-sync/internal"
)

// HandleMigrate processes migrate subcommands (up, down, reset, status, force).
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
		for i := 3; i < len(os.Args); i++ {
			if os.Args[i] == "--help" || os.Args[i] == "-h" {
				helpPkg.PrintMigrateDownHelp()
				os.Exit(0)
			}
		}
		yesFlag := false
		for i := 3; i < len(os.Args); i++ {
			if os.Args[i] == "--yes" {
				yesFlag = true
			}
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
