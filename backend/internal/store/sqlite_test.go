package store

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"harness_custom/internal/model"
)

func TestSQLiteStoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	st, err := OpenSQLite(ctx, filepath.Join(t.TempDir(), "harness.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()

	if err := st.Ping(ctx); err != nil {
		t.Fatalf("ping sqlite: %v", err)
	}

	u, err := st.CreateUser(ctx, "dev@example.com", "hash123")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if _, err := st.CreateUser(ctx, "dev@example.com", "hash123"); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("expected ErrDuplicate on duplicate email, got %v", err)
	}

	if err := st.UpsertAPIKey(ctx, u.ID, "opencode", []byte("ct"), []byte("nc"), "sk-...12", "https://opencode.ai/zen/v1", "openai"); err != nil {
		t.Fatalf("upsert key: %v", err)
	}
	keys, err := st.ListAPIKeyMeta(ctx, u.ID)
	if err != nil || len(keys) != 1 || keys[0].KeyHint != "sk-...12" || keys[0].BaseURL != "https://opencode.ai/zen/v1" {
		t.Fatalf("unexpected keys: %+v err=%v", keys, err)
	}

	sess, err := st.CreateSession(ctx, Session{
		UserID:        u.ID,
		Title:         "Desktop Demo",
		Provider:      "openrouter",
		ModelID:       "openrouter/free",
		Mode:          "action",
		WorkspacePath: filepath.Join(t.TempDir(), "ws"),
		Status:        "running",
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	if _, err := st.AppendMessage(ctx, sess.ID, model.Message{Role: model.RoleUser, Content: "hello"}); err != nil {
		t.Fatalf("append message: %v", err)
	}
	tc, err := st.CreateToolCall(ctx, sess.ID, "call_1", "read_file", json.RawMessage(`{"path":"a.txt"}`), "read", "running")
	if err != nil {
		t.Fatalf("create tool call: %v", err)
	}
	if err := st.CompleteToolCall(ctx, sess.ID, "call_1", "completed", "ok", false, 12); err != nil {
		t.Fatalf("complete tool call: %v", err)
	}
	appr, err := st.CreateApproval(ctx, sess.ID, tc.ID, "tool_call", map[string]any{"tool_name": "read_file"})
	if err != nil {
		t.Fatalf("create approval: %v", err)
	}
	resolved, err := st.ResolveApproval(ctx, appr.ID, sess.ID, "approved")
	if err != nil || resolved.Decision != "approved" {
		t.Fatalf("resolve approval: %+v err=%v", resolved, err)
	}
	if err := st.RecordUsage(ctx, sess.ID, u.ID, "openrouter/free", 1, model.Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15}, 4); err != nil {
		t.Fatalf("record usage: %v", err)
	}
	usage, err := st.GetSessionUsage(ctx, sess.ID)
	if err != nil || usage.TotalTokens != 15 || usage.SavedTokens != 4 {
		t.Fatalf("unexpected usage: %+v err=%v", usage, err)
	}
	if err := st.ResetStaleSessions(ctx); err != nil {
		t.Fatalf("reset stale: %v", err)
	}
	got, err := st.GetSessionForUser(ctx, sess.ID, u.ID)
	if err != nil || got.Status != "idle" {
		t.Fatalf("expected idle after reset, got %+v err=%v", got, err)
	}
}
