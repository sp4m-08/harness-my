package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness_custom/internal/config"
	"harness_custom/internal/model"
	"harness_custom/internal/modes"
	"harness_custom/internal/tools"
)

type denyGate struct{}

func (denyGate) RequestToolApproval(context.Context, ToolApprovalRequest) (bool, error) {
	return false, nil
}
func (denyGate) RequestPlanApproval(context.Context, string) (bool, error) { return true, nil }

func mustMode(t *testing.T, name string, auto bool) modes.Policy {
	t.Helper()
	reg, err := config.LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	spec, ok := reg.FindMode(name)
	if !ok {
		t.Fatalf("mode %s not found", name)
	}
	return modes.NewPolicy(spec, auto)
}

func TestRunnerToolLoopWithFakeModel(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "README.md"), []byte("hello harness"), 0o644); err != nil {
		t.Fatal(err)
	}

	fake := &model.FakeProvider{
		Turns: []model.FakeTurn{
			{
				Events: []model.StreamEvent{
					{
						Type: model.EventToolCall,
						ToolCall: &model.ToolCall{
							ID:        "call_1",
							Name:      "read_file",
							Arguments: json.RawMessage(`{"path":"README.md"}`),
						},
					},
					{Type: model.EventUsage, Usage: &model.Usage{PromptTokens: 20, CompletionTokens: 10, TotalTokens: 30}},
					{Type: model.EventDone, StopReason: "tool_calls"},
				},
			},
			{
				Events: []model.StreamEvent{
					{Type: model.EventTextDelta, TextDelta: "The file says hello harness."},
					{Type: model.EventUsage, Usage: &model.Usage{PromptTokens: 40, CompletionTokens: 8, TotalTokens: 48}},
					{Type: model.EventDone, StopReason: "stop"},
				},
			},
		},
	}

	res, err := NewRunner().Run(context.Background(), RunConfig{
		SessionID:     "sess-1",
		WorkspaceRoot: ws,
		Provider:      fake,
		APIKey:        "test-key",
		Model:         config.ModelSpec{ID: "fake/model", ContextWindow: 8000, SupportsTools: true},
		Mode:          mustMode(t, "action", true),
		Tools:         tools.NewDefaultRegistry(),
		MaxSteps:      5,
	}, nil, "Read README.md")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.StopReason != "completed" {
		t.Fatalf("expected completed, got %s", res.StopReason)
	}
	if res.TotalUsage.TotalTokens != 78 {
		t.Fatalf("expected 78 total tokens, got %d", res.TotalUsage.TotalTokens)
	}
	// Tool output sent to the 2nd turn must include untrusted marker and file content.
	if len(fake.Requests) != 2 {
		t.Fatalf("expected 2 provider calls, got %d", len(fake.Requests))
	}
	lastToolMsg := fake.Requests[1].Messages[len(fake.Requests[1].Messages)-1]
	if !strings.Contains(lastToolMsg.Content, "UNTRUSTED WORKSPACE DATA") || !strings.Contains(lastToolMsg.Content, "hello harness") {
		t.Fatalf("unexpected tool message content: %s", lastToolMsg.Content)
	}
}

func TestRunnerBlocksDisallowedToolInPlanMode(t *testing.T) {
	ws := t.TempDir()
	fake := &model.FakeProvider{
		Turns: []model.FakeTurn{
			{
				Events: []model.StreamEvent{
					{
						Type: model.EventToolCall,
						ToolCall: &model.ToolCall{
							ID:        "call_write",
							Name:      "write_file",
							Arguments: json.RawMessage(`{"path":"evil.txt","content":"nope"}`),
						},
					},
					{Type: model.EventDone, StopReason: "tool_calls"},
				},
			},
			{
				Events: []model.StreamEvent{
					{Type: model.EventTextDelta, TextDelta: "Here is my plan."},
					{Type: model.EventDone, StopReason: "stop"},
				},
			},
		},
	}

	_, err := NewRunner().Run(context.Background(), RunConfig{
		SessionID:     "sess-plan",
		WorkspaceRoot: ws,
		Provider:      fake,
		APIKey:        "test-key",
		Model:         config.ModelSpec{ID: "fake/model", ContextWindow: 8000, SupportsTools: true},
		Mode:          mustMode(t, "plan", false),
		Tools:         tools.NewDefaultRegistry(),
		Gate:          NopGate{},
	}, nil, "Try writing a file")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(ws, "evil.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("evil.txt must NOT be created in plan mode")
	}
	toolReply := fake.Requests[1].Messages[len(fake.Requests[1].Messages)-1].Content
	if !strings.Contains(toolReply, "forbidden") {
		t.Fatalf("expected forbidden tool error, got %s", toolReply)
	}
}

func TestRunnerRespectsApprovalRejectionAndRetries(t *testing.T) {
	ws := t.TempDir()
	fake := &model.FakeProvider{
		Turns: []model.FakeTurn{
			{Err: &model.ProviderError{StatusCode: 503, Message: "temporary", Retryable: true}},
			{
				Events: []model.StreamEvent{
					{
						Type: model.EventToolCall,
						ToolCall: &model.ToolCall{
							ID:        "call_w",
							Name:      "write_file",
							Arguments: json.RawMessage(`{"path":"blocked.txt","content":"hi"}`),
						},
					},
					{Type: model.EventDone, StopReason: "tool_calls"},
				},
			},
			{
				Events: []model.StreamEvent{
					{Type: model.EventTextDelta, TextDelta: "Okay, skipped writing."},
					{Type: model.EventDone, StopReason: "stop"},
				},
			},
		},
	}

	res, err := NewRunner().Run(context.Background(), RunConfig{
		SessionID:     "sess-reject",
		WorkspaceRoot: ws,
		Provider:      fake,
		APIKey:        "test-key",
		Model:         config.ModelSpec{ID: "fake/model", ContextWindow: 8000, SupportsTools: true},
		Mode:          mustMode(t, "action", false),
		Tools:         tools.NewDefaultRegistry(),
		Gate:          denyGate{},
	}, nil, "Write a file")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.StopReason != "completed" {
		t.Fatalf("expected completed, got %s", res.StopReason)
	}
	if _, statErr := os.Stat(filepath.Join(ws, "blocked.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("blocked.txt must not exist after rejection")
	}
}
