package sandbox

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestLocalSandboxRunsInWorkspace(t *testing.T) {
	ws := t.TempDir()
	sb := NewLocalSandbox()
	ctx := context.Background()

	id, err := sb.EnsureStarted(ctx, "sess-local", ws)
	if err != nil || !strings.HasPrefix(id, "local:") {
		t.Fatalf("unexpected EnsureStarted result id=%q err=%v", id, err)
	}

	res, err := sb.Exec(ctx, "sess-local", "echo hello-local", 5*time.Second)
	if err != nil {
		t.Fatalf("exec failed: %v", err)
	}
	if res.ExitCode != 0 || !strings.Contains(res.Output, "hello-local") {
		t.Fatalf("unexpected output: code=%d out=%q", res.ExitCode, res.Output)
	}
	if err := sb.Stop(ctx, "sess-local"); err != nil {
		t.Fatalf("stop failed: %v", err)
	}
}
