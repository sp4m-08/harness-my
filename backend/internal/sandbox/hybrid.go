package sandbox

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// LocalSandbox executes commands directly on the user's hardware, scoped to the
// session's workspace directory with strict timeouts and bounded output.
type LocalSandbox struct {
	maxTimeout time.Duration
	mu         sync.Mutex
	dirs       map[string]string
}

func NewLocalSandbox() *LocalSandbox {
	return &LocalSandbox{
		maxTimeout: 30 * time.Second,
		dirs:       map[string]string{},
	}
}

func (l *LocalSandbox) EnsureStarted(_ context.Context, sessionID, workspaceHostDir string) (string, error) {
	abs, err := filepath.Abs(workspaceHostDir)
	if err != nil {
		return "", fmt.Errorf("resolve workspace: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("workspace directory does not exist: %s", abs)
	}
	l.mu.Lock()
	l.dirs[sessionID] = abs
	l.mu.Unlock()
	return "local:" + sessionID, nil
}

func (l *LocalSandbox) Exec(ctx context.Context, sessionID, command string, timeout time.Duration) (ExecResult, error) {
	l.mu.Lock()
	dir := l.dirs[sessionID]
	l.mu.Unlock()
	if dir == "" {
		return ExecResult{}, fmt.Errorf("local workspace not initialized for session %s", sessionID)
	}
	if timeout <= 0 || timeout > l.maxTimeout {
		timeout = l.maxTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(runCtx, "powershell", "-NoProfile", "-NonInteractive", "-Command", command)
	} else {
		cmd = exec.CommandContext(runCtx, "sh", "-c", command)
	}
	cmd.Dir = dir
	hideConsoleWindow(cmd)

	var buf limitedBuffer
	buf.limit = 128 * 1024
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	start := time.Now()
	err := cmd.Run()
	elapsed := time.Since(start).Milliseconds()

	exitCode := 0
	timedOut := runCtx.Err() == context.DeadlineExceeded
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else if timedOut {
			exitCode = 124
		} else {
			exitCode = 1
		}
	}
	out := strings.TrimSpace(buf.String())
	if timedOut {
		out += "\n[command timed out]"
	}
	return ExecResult{
		Output:     out,
		ExitCode:   exitCode,
		DurationMs: elapsed,
		TimedOut:   timedOut,
	}, nil
}

func (l *LocalSandbox) Stop(_ context.Context, sessionID string) error {
	l.mu.Lock()
	delete(l.dirs, sessionID)
	l.mu.Unlock()
	return nil
}

// HybridSandbox uses isolated Docker containers when Docker + the sandbox image
// are available, and transparently falls back to LocalSandbox on desktop hardware without Docker.
type HybridSandbox struct {
	docker *DockerSandbox
	local  *LocalSandbox

	mu    sync.Mutex
	modes map[string]string // sessionID -> "docker" | "local"
}

func NewHybridSandbox(image string) *HybridSandbox {
	return &HybridSandbox{
		docker: NewDockerSandbox(image),
		local:  NewLocalSandbox(),
		modes:  map[string]string{},
	}
}

func (h *HybridSandbox) IsDockerSession(sessionID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.modes[sessionID] == "docker"
}

func (h *HybridSandbox) EnsureStarted(ctx context.Context, sessionID, workspaceHostDir string) (string, error) {
	h.mu.Lock()
	mode := h.modes[sessionID]
	h.mu.Unlock()

	if mode == "docker" {
		return h.docker.EnsureStarted(ctx, sessionID, workspaceHostDir)
	}
	if mode == "local" {
		return h.local.EnsureStarted(ctx, sessionID, workspaceHostDir)
	}

	if h.dockerAvailable(ctx) {
		if id, err := h.docker.EnsureStarted(ctx, sessionID, workspaceHostDir); err == nil {
			h.mu.Lock()
			h.modes[sessionID] = "docker"
			h.mu.Unlock()
			return id, nil
		}
	}

	id, err := h.local.EnsureStarted(ctx, sessionID, workspaceHostDir)
	if err != nil {
		return "", err
	}
	h.mu.Lock()
	h.modes[sessionID] = "local"
	h.mu.Unlock()
	return id, nil
}

func (h *HybridSandbox) Exec(ctx context.Context, sessionID, command string, timeout time.Duration) (ExecResult, error) {
	h.mu.Lock()
	mode := h.modes[sessionID]
	h.mu.Unlock()
	if mode == "docker" {
		return h.docker.Exec(ctx, sessionID, command, timeout)
	}
	return h.local.Exec(ctx, sessionID, command, timeout)
}

func (h *HybridSandbox) Stop(ctx context.Context, sessionID string) error {
	h.mu.Lock()
	mode := h.modes[sessionID]
	delete(h.modes, sessionID)
	h.mu.Unlock()
	if mode == "docker" {
		return h.docker.Stop(ctx, sessionID)
	}
	return h.local.Stop(ctx, sessionID)
}

func (h *HybridSandbox) dockerAvailable(ctx context.Context) bool {
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, "docker", "image", "inspect", h.docker.image)
	return cmd.Run() == nil
}
