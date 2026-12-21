package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ExecResult captures bounded stdout/stderr and exit code from a sandboxed command.
type ExecResult struct {
	Output     string
	ExitCode   int
	DurationMs int64
	TimedOut   bool
}

// Sandbox manages isolated execution environments per coding session.
type Sandbox interface {
	EnsureStarted(ctx context.Context, sessionID, workspaceHostDir string) (string, error)
	Exec(ctx context.Context, sessionID, command string, timeout time.Duration) (ExecResult, error)
	Stop(ctx context.Context, sessionID string) error
}

// DockerSandbox runs one locked-down non-root Docker container per session.
type DockerSandbox struct {
	image      string
	maxTimeout time.Duration
	mu         sync.Mutex
	containers map[string]string
}

// NewDockerSandbox creates a Docker-backed sandbox manager.
func NewDockerSandbox(image string) *DockerSandbox {
	if strings.TrimSpace(image) == "" {
		image = "harness-sandbox:latest"
	}
	return &DockerSandbox{
		image:      image,
		maxTimeout: 30 * time.Second,
		containers: map[string]string{},
	}
}

// ContainerName returns a deterministic safe Docker container name for a session.
func ContainerName(sessionID string) string {
	clean := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, sessionID)
	if len(clean) > 40 {
		clean = clean[:40]
	}
	return "harness-sbx-" + clean
}

// BuildRunArgs builds hardened docker run arguments with no network, non-root user,
// dropped capabilities, resource limits, read-only rootfs, and only the workspace bind mount.
func BuildRunArgs(containerName, workspaceHostDir, image string) []string {
	absWS, err := filepath.Abs(workspaceHostDir)
	if err == nil {
		workspaceHostDir = absWS
	}
	return []string{
		"run", "-d", "--rm",
		"--name", containerName,
		"--network=none",
		"--user", "1000:1000",
		"--cap-drop=ALL",
		"--security-opt", "no-new-privileges",
		"--cpus=1.0",
		"--memory=512m",
		"--memory-swap=512m",
		"--pids-limit=64",
		"--read-only",
		"--tmpfs", "/tmp:rw,noexec,nosuid,size=64m",
		"--mount", fmt.Sprintf("type=bind,src=%s,dst=/workspace", workspaceHostDir),
		"-w", "/workspace",
		image,
		"sleep", "infinity",
	}
}

func (d *DockerSandbox) EnsureStarted(ctx context.Context, sessionID, workspaceHostDir string) (string, error) {
	name := ContainerName(sessionID)

	d.mu.Lock()
	existing := d.containers[sessionID]
	d.mu.Unlock()

	if existing != "" {
		check := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{.State.Running}}", name)
		out, err := check.Output()
		if err == nil && strings.TrimSpace(string(out)) == "true" {
			return name, nil
		}
	}

	// Clean up any stale container with the same deterministic name.
	_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()

	args := BuildRunArgs(name, workspaceHostDir, d.image)
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("start docker sandbox (%s): %w: %s", d.image, err, strings.TrimSpace(stderr.String()))
	}

	d.mu.Lock()
	d.containers[sessionID] = name
	d.mu.Unlock()
	return name, nil
}

func (d *DockerSandbox) Exec(ctx context.Context, sessionID, command string, timeout time.Duration) (ExecResult, error) {
	if timeout <= 0 || timeout > d.maxTimeout {
		timeout = d.maxTimeout
	}
	name := ContainerName(sessionID)
	d.mu.Lock()
	if known := d.containers[sessionID]; known != "" {
		name = known
	}
	d.mu.Unlock()

	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	cmd := exec.CommandContext(execCtx, "docker", "exec", "-i", name, "sh", "-lc", command)
	var combined limitedBuffer
	combined.limit = 64 * 1024
	cmd.Stdout = &combined
	cmd.Stderr = &combined

	err := cmd.Run()
	elapsed := time.Since(start).Milliseconds()

	if errors.Is(execCtx.Err(), context.DeadlineExceeded) {
		return ExecResult{
			Output:     combined.String() + "\n[command timed out]",
			ExitCode:   124,
			DurationMs: elapsed,
			TimedOut:   true,
		}, nil
	}

	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			return ExecResult{}, fmt.Errorf("docker exec failed: %w (%s)", err, combined.String())
		}
	}

	return ExecResult{
		Output:     combined.String(),
		ExitCode:   exitCode,
		DurationMs: elapsed,
	}, nil
}

func (d *DockerSandbox) Stop(ctx context.Context, sessionID string) error {
	name := ContainerName(sessionID)
	d.mu.Lock()
	delete(d.containers, sessionID)
	d.mu.Unlock()
	_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()
	return nil
}

type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	rem := l.limit - l.buf.Len()
	if rem <= 0 {
		l.truncated = true
		return len(p), nil
	}
	if len(p) > rem {
		l.buf.Write(p[:rem])
		l.truncated = true
		return len(p), nil
	}
	return l.buf.Write(p)
}

func (l *limitedBuffer) String() string {
	if l.truncated {
		return l.buf.String() + "\n[output truncated at 64KB]"
	}
	return l.buf.String()
}
