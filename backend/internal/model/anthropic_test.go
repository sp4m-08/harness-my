package model

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnthropicStreamChatParsesTextAndToolUse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/messages" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "sk-ant-test" || r.Header.Get("anthropic-version") != anthropicVersion {
			t.Fatalf("missing anthropic auth headers")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(strings.Join([]string{
			`data: {"type":"message_start","message":{"usage":{"input_tokens":12,"output_tokens":1}}}`,
			`data: {"type":"content_block_start","index":0,"content_block":{"type":"text"}}`,
			`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Checking..."}}`,
			`data: {"type":"content_block_stop","index":0}`,
			`data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"read_file"}}`,
			`data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"path\":"}}`,
			`data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"\"README.md\"}"}}`,
			`data: {"type":"content_block_stop","index":1}`,
			`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":9}}`,
			`data: {"type":"message_stop"}`,
			"",
		}, "\n")))
	}))
	defer srv.Close()

	prov := NewAnthropicProvider(srv.URL)
	ch, err := prov.StreamChat(context.Background(), "sk-ant-test", ChatRequest{
		Model: "claude-sonnet-4-20250514",
		Messages: []Message{
			{Role: RoleSystem, Content: "Be brief."},
			{Role: RoleUser, Content: "Read README"},
		},
		Tools: []ToolSpec{{Name: "read_file", Parameters: map[string]any{"type": "object"}}},
	})
	if err != nil {
		t.Fatalf("stream error: %v", err)
	}

	var text string
	var gotTool *ToolCall
	var gotUsage *Usage
	var stop string
	for ev := range ch {
		switch ev.Type {
		case EventTextDelta:
			text += ev.TextDelta
		case EventToolCall:
			gotTool = ev.ToolCall
		case EventUsage:
			gotUsage = ev.Usage
		case EventDone:
			stop = ev.StopReason
		case EventError:
			t.Fatalf("unexpected stream error: %v", ev.Err)
		}
	}
	if text != "Checking..." {
		t.Fatalf("expected Checking..., got %q", text)
	}
	if gotTool == nil || gotTool.Name != "read_file" {
		t.Fatalf("expected tool_use read_file, got %+v", gotTool)
	}
	var args map[string]string
	if err := json.Unmarshal(gotTool.Arguments, &args); err != nil || args["path"] != "README.md" {
		t.Fatalf("unexpected tool args: %s err=%v", string(gotTool.Arguments), err)
	}
	if gotUsage == nil || gotUsage.TotalTokens != 21 || stop != "tool_use" {
		t.Fatalf("unexpected usage=%+v stop=%q", gotUsage, stop)
	}
}
