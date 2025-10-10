package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	helpPkg "github.com/PortNumber53/task-sync/help"
	"github.com/PortNumber53/task-sync/internal/shellbroker"
	"github.com/gorilla/websocket"
)

// HandleShell executes a command inside a managed container via the shell broker.
func HandleShell() {
	if len(os.Args) < 4 {
		fmt.Println("Error: shell subcommand requires a container and a command.")
		helpPkg.PrintShellHelp()
		os.Exit(1)
	}

	container := os.Args[2]
	cmdParts := os.Args[3:]
	command := strings.Join(cmdParts, " ")
	if strings.TrimSpace(command) == "" {
		fmt.Println("Error: command must not be empty.")
		helpPkg.PrintShellHelp()
		os.Exit(1)
	}

	if used, exitCode := execViaServer(container, command); used {
		os.Exit(exitCode)
	}

	fmt.Fprintf(os.Stderr, "[shell] using local fallback for container %s\n", container)
	broker := shellbroker.Get()

	output, exitCode, err := broker.Exec(container, command)
	if output != "" {
		fmt.Print(output)
		if !strings.HasSuffix(output, "\n") {
			fmt.Println()
		}
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "shell command failed: %v\n", err)
	}

	if exitCode != 0 {
		os.Exit(exitCode)
	}
}

func execViaServer(container, command string) (used bool, exitCode int) {
	wsURL := os.Getenv("TASK_SYNC_SHELL_WS")
	if wsURL == "" {
		wsURL = "ws://127.0.0.1:8064/ws/shell"
	}

	fmt.Fprintf(os.Stderr, "[shell] attempting websocket at %s\n", wsURL)
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[shell] websocket dial failed: %v\n", err)
		return false, 0
	}
	defer conn.Close()

	type shellRequest struct {
		Container string `json:"container"`
		Command   string `json:"command"`
	}
	type shellResponse struct {
		Container string `json:"container"`
		Command   string `json:"command"`
		Output    string `json:"output"`
		ExitCode  int    `json:"exit_code"`
		Error     string `json:"error"`
	}

	conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err := conn.WriteJSON(shellRequest{Container: container, Command: command}); err != nil {
		fmt.Fprintf(os.Stderr, "[shell] websocket write failed: %v\n", err)
		return false, 0
	}

	exitCode = 0
	for {
		conn.SetReadDeadline(time.Now().Add(30 * time.Second))
		var resp shellResponse
		if err := conn.ReadJSON(&resp); err != nil {
			fmt.Fprintf(os.Stderr, "[shell] websocket read failed: %v\n", err)
			return true, 1
		}

		if resp.Output != "" {
			fmt.Print(resp.Output)
			if !strings.HasSuffix(resp.Output, "\n") {
				fmt.Println()
			}
			continue
		}

		if resp.Error != "" {
			fmt.Fprintf(os.Stderr, "shell command failed: %v\n", errors.New(resp.Error))
		}

		fmt.Fprintf(os.Stderr, "[shell] executed via websocket (exit=%d)\n", resp.ExitCode)
		return true, resp.ExitCode
	}
}
