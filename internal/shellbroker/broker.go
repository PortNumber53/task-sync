package shellbroker

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	brokerSentinel = "__SB_EXIT__:"
	readyMarker    = "__SB_READY__"
)

var (
	brokerOnce sync.Once
	brokerInst *Broker
)

// Broker manages persistent shell sessions for containers.
type Broker struct {
	mu       sync.Mutex
	sessions map[string]*shellSession
}

// Get returns the singleton broker instance.
func Get() *Broker {
	brokerOnce.Do(func() {
		brokerInst = &Broker{sessions: make(map[string]*shellSession)}
	})
	return brokerInst
}

// Shutdown closes all active sessions.
func (b *Broker) Shutdown() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for name, sess := range b.sessions {
		sess.Close()
		delete(b.sessions, name)
	}
}

// Exec runs the provided command within the specified container shell session.
// It returns the combined stdout/stderr output and the command's exit code.
func (b *Broker) Exec(container string, command string) (string, int, error) {
	sess, err := b.ensureSession(container)
	if err != nil {
		return "", -1, err
	}
	return sess.Exec(command)
}

// ExecStream runs the provided command and streams stdout via the supplied writer.
func (b *Broker) ExecStream(container string, command string, w io.Writer) (int, error) {
	sess, err := b.ensureSession(container)
	if err != nil {
		return -1, err
	}
	return sess.ExecStream(command, w)
}

func (b *Broker) ensureSession(container string) (*shellSession, error) {
	b.mu.Lock()
	sess, ok := b.sessions[container]
	b.mu.Unlock()

	if ok && !sess.IsDead() {
		return sess, nil
	}

	newSess, err := newShellSession(container)
	if err != nil {
		return nil, err
	}

	b.mu.Lock()
	b.sessions[container] = newSess
	b.mu.Unlock()

	return newSess, nil
}

type shellSession struct {
	container string
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    *bufio.Reader
	mu        sync.Mutex
	dead      bool
	deadMu    sync.Mutex
	waitOnce  sync.Once
	lastReady time.Time
}

func newShellSession(container string) (*shellSession, error) {
	cmd := exec.Command("docker", "exec", "-i", container, "/bin/sh")

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("shellbroker: stdout pipe failed: %w", err)
	}
	cmd.Stderr = cmd.Stdout

	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("shellbroker: stdin pipe failed: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("shellbroker: failed to start shell for %s: %w", container, err)
	}

	sess := &shellSession{
		container: container,
		cmd:       cmd,
		stdin:     stdinPipe,
		stdout:    bufio.NewReader(stdoutPipe),
	}

	go sess.watch()

	if err := sess.sendReady(); err != nil {
		sess.Close()
		return nil, err
	}

	return sess, nil
}

func (s *shellSession) watch() {
	err := s.cmd.Wait()
	s.deadMu.Lock()
	s.dead = true
	s.deadMu.Unlock()
	if err != nil {
		// No-op: errors surfaced on next session use.
	}
}

func (s *shellSession) IsDead() bool {
	s.deadMu.Lock()
	defer s.deadMu.Unlock()
	return s.dead
}

func (s *shellSession) sendReady() error {
	if _, err := s.stdin.Write([]byte("printf '" + readyMarker + "\\n'\n")); err != nil {
		return err
	}
	for {
		line, err := s.stdout.ReadString('\n')
		if err != nil {
			return err
		}
		if strings.Contains(line, readyMarker) {
			s.lastReady = time.Now()
			return nil
		}
	}
}

func (s *shellSession) Exec(command string) (string, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.IsDead() {
		return "", -1, fmt.Errorf("shellbroker: shell for %s is not running", s.container)
	}

	if command == "" {
		command = ":"
	}

	if _, err := s.stdin.Write([]byte(command + "\n")); err != nil {
		return "", -1, err
	}
	if _, err := s.stdin.Write([]byte("printf '" + brokerSentinel + "%d\\n' $?\n")); err != nil {
		return "", -1, err
	}

	var output strings.Builder
	exitCode := 0

	for {
		line, err := s.stdout.ReadString('\n')
		if err != nil {
			return output.String(), -1, err
		}
		if strings.HasPrefix(line, brokerSentinel) {
			trimmed := strings.TrimPrefix(strings.TrimSpace(line), brokerSentinel)
			fmt.Sscanf(trimmed, "%d", &exitCode)
			break
		}
		output.WriteString(line)
	}

	if exitCode != 0 {
		return output.String(), exitCode, fmt.Errorf("command exited with code %d", exitCode)
	}
	return output.String(), 0, nil
}

func (s *shellSession) ExecStream(command string, w io.Writer) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.IsDead() {
		return -1, fmt.Errorf("shellbroker: shell for %s is not running", s.container)
	}

	if command == "" {
		command = ":"
	}

	if _, err := s.stdin.Write([]byte(command + "\n")); err != nil {
		return -1, err
	}
	if _, err := s.stdin.Write([]byte("printf '" + brokerSentinel + "%d\\n' $?\n")); err != nil {
		return -1, err
	}

	exitCode := 0
	for {
		line, err := s.stdout.ReadString('\n')
		if err != nil {
			return -1, err
		}
		if strings.HasPrefix(line, brokerSentinel) {
			trimmed := strings.TrimPrefix(strings.TrimSpace(line), brokerSentinel)
			fmt.Sscanf(trimmed, "%d", &exitCode)
			break
		}
		if _, err := w.Write([]byte(line)); err != nil {
			return -1, err
		}
	}

	if exitCode != 0 {
		return exitCode, fmt.Errorf("command exited with code %d", exitCode)
	}
	return 0, nil
}

func (s *shellSession) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stdin != nil {
		_ = s.stdin.Close()
	}
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	s.deadMu.Lock()
	s.dead = true
	s.deadMu.Unlock()
}
