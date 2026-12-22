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

func TestRunnerDefaultsEffortTempPonytailAndPrunesOldTools(t *testing.T) {
	ws := t.TempDir()
	fake := &model.FakeProvider{
		Turns: []model.FakeTurn{
			{
				Events: []model.StreamEvent{
					{Type: model.EventTextDelta, TextDelta: "ok"},
					{Type: model.EventDone, StopReason: "stop"},
				},
			},
		},
	}

	oldHistory := []model.Message{
		{Role: model.RoleUser, Content: "step 1"},
		{Role: model.RoleAssistant, ToolCalls: []model.ToolCall{{ID: "c1", Name: "read_file"}}},
		{Role: model.RoleTool, ToolCallID: "c1", Content: strings.Repeat("x", 600)},
		{Role: model.RoleAssistant, Content: "step 1 done"},
		{Role: model.RoleUser, Content: "step 2"},
		{Role: model.RoleAssistant, Content: "step 2 done"},
	}

	res, err := NewRunner().Run(context.Background(), RunConfig{
		SessionID:     "sess-defaults",
		WorkspaceRoot: ws,
		Provider:      fake,
		APIKey:        "test-key",
		Model: config.ModelSpec{
			ID:                "google/gemma-4-31b-it:free",
			ContextWindow:     262144,
			SupportsTools:     true,
			SupportsReasoning: true,
			ReasoningEfforts:  []string{"low", "medium", "high"},
			FallbackModels:    []string{"google/gemma-4-31b-it:free", "openrouter/free"},
		},
		Mode:          mustMode(t, "plan", false),
		PonytailLevel: "full",
		Tools:         tools.NewDefaultRegistry(),
		Gate:          NopGate{},
	}, oldHistory, "Check again")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	req := fake.Requests[0]
	if req.ReasoningEffort != "high" {
		t.Fatalf("expected plan mode default reasoning effort 'high', got %q", req.ReasoningEffort)
	}
	if req.Temperature == nil || *req.Temperature != 0.15 {
		t.Fatalf("expected low temperature 0.15, got %v", req.Temperature)
	}
	if len(req.FallbackModels) != 2 {
		t.Fatalf("expected fallback models propagated, got %v", req.FallbackModels)
	}
	if !strings.Contains(req.Messages[0].Content, "Ponytail (full)") {
		t.Fatalf("expected Ponytail instructions in system prompt")
	}
	if !strings.Contains(req.Messages[3].Content, "compacted to save tokens") {
		t.Fatalf("expected old tool output to be pruned, got %q", req.Messages[3].Content)
	}
	if res.SavedTokens <= 0 {
		t.Fatalf("expected positive SavedTokens, got %d", res.SavedTokens)
	}
}

func TestRunnerLoadsAgentsMemoryAndTriggersVerificationHook(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "AGENTS.md"), []byte("Always run python3 -m unittest."), 0o644); err != nil {
		t.Fatal(err)
	}

	fake := &model.FakeProvider{
		Turns: []model.FakeTurn{
			{
				Events: []model.StreamEvent{
					{
						Type: model.EventToolCall,
						ToolCall: &model.ToolCall{
							ID:        "call_write",
							Name:      "write_file",
							Arguments: json.RawMessage(`{"path":"app.py","content":"print('hi')\n"}`),
						},
					},
					{Type: model.EventDone, StopReason: "tool_calls"},
				},
			},
			// Model tries to finish immediately after writing without verifying!
			{
				Events: []model.StreamEvent{
					{Type: model.EventTextDelta, TextDelta: "Done!"},
					{Type: model.EventDone, StopReason: "stop"},
				},
			},
			// After VERIFICATION HOOK nudge, model finishes.
			{
				Events: []model.StreamEvent{
					{Type: model.EventTextDelta, TextDelta: "Verified."},
					{Type: model.EventDone, StopReason: "stop"},
				},
			},
		},
	}

	res, err := NewRunner().Run(context.Background(), RunConfig{
		SessionID:     "sess-verify-hook",
		WorkspaceRoot: ws,
		Provider:      fake,
		APIKey:        "test-key",
		Model:         config.ModelSpec{ID: "fake/model", ContextWindow: 16000, SupportsTools: true},
		Mode:          mustMode(t, "action", true),
		Tools:         tools.NewDefaultRegistry(),
	}, nil, "Create app.py")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.StopReason != "completed" {
		t.Fatalf("expected completed, got %s", res.StopReason)
	}
	if len(fake.Requests) != 3 {
		t.Fatalf("expected 3 provider turns (write -> premature stop -> verification nudge), got %d", len(fake.Requests))
	}
	if !strings.Contains(fake.Requests[0].Messages[0].Content, "Always run python3 -m unittest.") {
		t.Fatalf("expected AGENTS.md memory in system prompt")
	}
	lastUserOrHook := fake.Requests[2].Messages[len(fake.Requests[2].Messages)-1]
	if !strings.Contains(lastUserOrHook.Content, "[VERIFICATION HOOK]") {
		t.Fatalf("expected [VERIFICATION HOOK] message on turn 3, got %q", lastUserOrHook.Content)
	}
}

func TestRunnerProgressiveSkillDisclosureAndDesignHook(t *testing.T) {
	ws := t.TempDir()
	fake := &model.FakeProvider{
		Turns: []model.FakeTurn{
			{
				Events: []model.StreamEvent{
					{
						Type: model.EventToolCall,
						ToolCall: &model.ToolCall{
							ID:        "call_html",
							Name:      "write_file",
							Arguments: json.RawMessage(`{"path":"index.html","content":"<h1>Hi</h1>"}`),
						},
					},
					{Type: model.EventDone, StopReason: "tool_calls"},
				},
			},
			// Model tries to stop after writing HTML without loading any design skill.
			{
				Events: []model.StreamEvent{
					{Type: model.EventTextDelta, TextDelta: "Built index.html."},
					{Type: model.EventDone, StopReason: "stop"},
				},
			},
			// Model responds to DESIGN SKILL HOOK by calling load_skill("impeccable").
			{
				Events: []model.StreamEvent{
					{
						Type: model.EventToolCall,
						ToolCall: &model.ToolCall{
							ID:        "call_skill",
							Name:      "load_skill",
							Arguments: json.RawMessage(`{"name":"impeccable"}`),
						},
					},
					{Type: model.EventDone, StopReason: "tool_calls"},
				},
			},
			{
				Events: []model.StreamEvent{
					{Type: model.EventTextDelta, TextDelta: "Polished with impeccable."},
					{Type: model.EventDone, StopReason: "stop"},
				},
			},
		},
	}

	res, err := NewRunner().Run(context.Background(), RunConfig{
		SessionID:     "sess-skills",
		WorkspaceRoot: ws,
		Provider:      fake,
		APIKey:        "test-key",
		Model:         config.ModelSpec{ID: "fake/model", ContextWindow: 32000, SupportsTools: true},
		Mode:          mustMode(t, "action", true),
		Tools:         tools.NewDefaultRegistry(),
	}, nil, "Build a landing page")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.StopReason != "completed" {
		t.Fatalf("expected completed, got %s", res.StopReason)
	}
	sys := fake.Requests[0].Messages[0].Content
	if !strings.Contains(sys, "`impeccable`") || !strings.Contains(sys, "`motion-design`") || !strings.Contains(sys, "load_skill") {
		t.Fatalf("expected progressive skills summary in system prompt")
	}
	// Turn 3 must receive [DESIGN SKILL HOOK].
	if len(fake.Requests) < 4 {
		t.Fatalf("expected at least 4 turns, got %d", len(fake.Requests))
	}
	hookMsg := fake.Requests[2].Messages[len(fake.Requests[2].Messages)-1]
	if !strings.Contains(hookMsg.Content, "[DESIGN SKILL HOOK]") {
		t.Fatalf("expected [DESIGN SKILL HOOK], got %q", hookMsg.Content)
	}
	// Turn 4 must receive the loaded impeccable skill body.
	skillToolMsg := fake.Requests[3].Messages[len(fake.Requests[3].Messages)-1]
	if !strings.Contains(skillToolMsg.Content, "# Skill: impeccable") {
		t.Fatalf("expected loaded impeccable skill output, got %q", skillToolMsg.Content)
	}
}
