package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompactOutputStripsANSIAndDuplicates(t *testing.T) {
	raw := "\x1b[32mPASS\x1b[0m\n\x1b[32mPASS\x1b[0m\n\x1b[32mPASS\x1b[0m\nloading 10%\rloading 100%\n\n\n"
	compacted, saved := CompactOutput(raw)
	if saved <= 0 {
		t.Fatalf("expected positive saved chars, got %d", saved)
	}
	if compacted != "PASS\n  ... (repeated)\nloading 100%" {
		t.Fatalf("unexpected compacted output: %q", compacted)
	}
}

func TestWrapWithRTK(t *testing.T) {
	got := WrapWithRTK("git status")
	if got == "git status" || got == "" {
		t.Fatalf("expected rtk wrapper for simple git command, got %q", got)
	}
	chained := "git status && echo ok"
	if WrapWithRTK(chained) != chained {
		t.Fatalf("chained commands must not be wrapped")
	}
}

func TestTruncateAndOffloadWritesLogFile(t *testing.T) {
	ws := t.TempDir()
	big := strings.Repeat("line-data-1234567890\n", 100)
	out, truncated := TruncateAndOffload(ExecutionContext{
		WorkspaceRoot: ws,
		CallID:        "call_abc/123",
	}, big, 200)
	if !truncated {
		t.Fatalf("expected truncated=true")
	}
	if !strings.Contains(out, ".harness_logs/call_abc_123.log") {
		t.Fatalf("expected log path in output, got %s", out)
	}
	raw, err := os.ReadFile(filepath.Join(ws, ".harness_logs", "call_abc_123.log"))
	if err != nil {
		t.Fatalf("expected offloaded log file: %v", err)
	}
	if string(raw) != big {
		t.Fatalf("offloaded content mismatch")
	}
}

func TestUpdateTasksToolWritesValidJSON(t *testing.T) {
	ws := t.TempDir()
	tool := updateTasksTool{}
	res, err := tool.Execute(context.Background(), ExecutionContext{WorkspaceRoot: ws}, json.RawMessage(`{
		"tasks": [
			{"id": "1", "title": "Build CLI", "status": "passing"},
			{"id": "2", "title": "Add tests", "status": "pending"}
		]
	}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Output, "1 passing") {
		t.Fatalf("unexpected summary: %s", res.Output)
	}
	if _, err := os.Stat(filepath.Join(ws, "tasks.json")); err != nil {
		t.Fatalf("expected tasks.json to exist: %v", err)
	}
	if _, err := tool.Execute(context.Background(), ExecutionContext{WorkspaceRoot: ws}, json.RawMessage(`{
		"tasks": [{"id": "1", "title": "Bad", "status": "bogus"}]
	}`)); err == nil {
		t.Fatalf("expected invalid status error")
	}
}
