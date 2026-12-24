package api

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"harness_custom/internal/agent"
	"harness_custom/internal/auth"
	"harness_custom/internal/config"
	"harness_custom/internal/model"
	"harness_custom/internal/modes"
	"harness_custom/internal/sandbox"
	"harness_custom/internal/skills"
	"harness_custom/internal/store"
	"harness_custom/internal/tools"
)

// SessionRuntime coordinates active background agent runs, cancellation,
// persistence, and interactive approval channels.
type SessionRuntime struct {
	store     store.Repository
	broker    *Broker
	cfg       config.Config
	registry  config.Registry
	tools     *tools.Registry
	skills    *skills.Catalog
	sandbox   sandbox.Sandbox
	providers map[string]model.Provider

	mu        sync.Mutex
	active    map[string]context.CancelFunc
	approvals map[string]chan bool
}

func NewSessionRuntime(
	st store.Repository,
	broker *Broker,
	cfg config.Config,
	reg config.Registry,
	tr *tools.Registry,
	sk *skills.Catalog,
	sb sandbox.Sandbox,
	providers map[string]model.Provider,
) *SessionRuntime {
	return &SessionRuntime{
		store:     st,
		broker:    broker,
		cfg:       cfg,
		registry:  reg,
		tools:     tr,
		skills:    sk,
		sandbox:   sb,
		providers: providers,
		active:    make(map[string]context.CancelFunc),
		approvals: make(map[string]chan bool),
	}
}

func (r *SessionRuntime) IsRunning(sessionID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.active[sessionID]
	return ok
}

func (r *SessionRuntime) Stop(sessionID string) bool {
	r.mu.Lock()
	cancel, ok := r.active[sessionID]
	r.mu.Unlock()
	if ok && cancel != nil {
		cancel()
		return true
	}
	return false
}

func (r *SessionRuntime) ResolveApproval(approvalID, decision string) bool {
	r.mu.Lock()
	ch, ok := r.approvals[approvalID]
	if ok {
		delete(r.approvals, approvalID)
	}
	r.mu.Unlock()
	if !ok {
		return false
	}
	ch <- (decision == "approved")
	close(ch)
	return true
}

func (r *SessionRuntime) StartRun(sess store.Session, prompt string) error {
	r.mu.Lock()
	if _, already := r.active[sess.ID]; already {
		r.mu.Unlock()
		return fmt.Errorf("session already has an active run")
	}

	runCtx, cancel := context.WithCancel(context.Background())
	r.active[sess.ID] = cancel
	r.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			r.mu.Lock()
			delete(r.active, sess.ID)
			r.mu.Unlock()
		}()
		r.executeRun(runCtx, sess, prompt)
	}()
	return nil
}

func (r *SessionRuntime) executeRun(ctx context.Context, sess store.Session, prompt string) {
	persistCtx := context.Background()

	modelSpec := r.registry.ResolveModel(sess.Provider, sess.ModelID)
	modeSpec, ok := r.registry.FindMode(sess.Mode)
	if !ok {
		r.broker.Publish(sess.ID, agent.AgentEvent{Type: "error", Data: map[string]any{"message": "unknown mode"}})
		_ = r.store.UpdateSessionStatus(persistCtx, sess.ID, "error", "")
		return
	}

	// Decrypt user's API key & resolve dynamic provider endpoint (OpenRouter, OpenAI, Anthropic, OpenCode, Freebuff, custom).
	ciphertext, nonce, baseURL, apiFormat, err := r.store.GetEncryptedAPIKey(persistCtx, sess.UserID, sess.Provider)
	if err != nil {
		msg := fmt.Sprintf("no API key saved for provider %q; please add your key in Keys", sess.Provider)
		r.broker.Publish(sess.ID, agent.AgentEvent{Type: "error", Data: map[string]any{"message": msg, "retryable": false}})
		r.broker.Publish(sess.ID, agent.AgentEvent{Type: "done", Data: map[string]any{"stop_reason": "missing_api_key"}})
		_ = r.store.UpdateSessionStatus(persistCtx, sess.ID, "error", "")
		return
	}
	apiKey, err := auth.DecryptAPIKey(r.cfg.EncryptionKey, ciphertext, nonce)
	if err != nil {
		r.broker.Publish(sess.ID, agent.AgentEvent{Type: "error", Data: map[string]any{"message": "failed to decrypt saved API key"}})
		_ = r.store.UpdateSessionStatus(persistCtx, sess.ID, "error", "")
		return
	}
	provider := r.resolveProvider(sess.Provider, baseURL, apiFormat)
	if provider == nil {
		r.broker.Publish(sess.ID, agent.AgentEvent{Type: "error", Data: map[string]any{"message": "provider endpoint not configured"}})
		_ = r.store.UpdateSessionStatus(persistCtx, sess.ID, "error", "")
		return
	}

	// Load persisted message history so sessions survive page reloads and server restarts.
	storedMsgs, err := r.store.ListMessages(persistCtx, sess.ID)
	if err != nil {
		r.broker.Publish(sess.ID, agent.AgentEvent{Type: "error", Data: map[string]any{"message": "failed to load message history"}})
		_ = r.store.UpdateSessionStatus(persistCtx, sess.ID, "error", "")
		return
	}
	history := make([]model.Message, 0, len(storedMsgs))
	for _, m := range storedMsgs {
		history = append(history, model.Message{
			Role:       model.Role(m.Role),
			Content:    m.Content,
			Reasoning:  m.ReasoningContent,
			ToolCalls:  m.ToolCalls,
			ToolCallID: m.ToolCallID,
		})
	}

	_ = r.store.UpdateSessionStatus(persistCtx, sess.ID, "running", "")

	sink := &runtimeSink{
		rt:        r,
		sessionID: sess.ID,
		userID:    sess.UserID,
		modelID:   sess.ModelID,
	}
	gate := &runtimeGate{
		rt:        r,
		sessionID: sess.ID,
	}

	res, runErr := agent.NewRunner().Run(ctx, agent.RunConfig{
		SessionID:       sess.ID,
		WorkspaceRoot:   sess.WorkspacePath,
		Provider:        provider,
		APIKey:          apiKey,
		Model:           modelSpec,
		Mode:            modes.NewPolicy(modeSpec, sess.AutoApprove),
		ReasoningEffort: sess.ReasoningEffort,
		PonytailLevel:   sess.PonytailLevel,
		Tools:           r.tools,
		Skills:          r.skills,
		Sandbox:         r.sandbox,
		Sink:            sink,
		Gate:            gate,
		MaxSteps:        20,
		RunTimeout:      10 * time.Minute,
		ExistingSummary: sess.Summary,
	}, history, prompt)

	for _, msg := range res.NewMessages {
		_, _ = r.store.AppendMessage(persistCtx, sess.ID, msg)
	}

	finalStatus := "idle"
	if runErr != nil && res.StopReason != "cancelled" {
		finalStatus = "error"
	} else if res.StopReason == "cancelled" {
		finalStatus = "stopped"
	}
	_ = r.store.UpdateSessionStatus(persistCtx, sess.ID, finalStatus, res.Summary)
	r.broker.Publish(sess.ID, agent.AgentEvent{
		Type: "session.status",
		Data: map[string]any{"status": finalStatus, "mode": sess.Mode, "reason": res.StopReason},
	})
	r.broker.Publish(sess.ID, agent.AgentEvent{
		Type: "done",
		Data: map[string]any{"stop_reason": res.StopReason},
	})
}

type runtimeSink struct {
	rt        *SessionRuntime
	sessionID string
	userID    string
	modelID   string
}

func (s *runtimeSink) Emit(_ context.Context, ev agent.AgentEvent) {
	persistCtx := context.Background()
	switch ev.Type {
	case "tool.call_started":
		callID, _ := ev.Data["call_id"].(string)
		name, _ := ev.Data["name"].(string)
		perm, _ := ev.Data["permission"].(string)
		var args json.RawMessage
		if raw, ok := ev.Data["arguments"].(json.RawMessage); ok {
			args = raw
		}
		_, _ = s.rt.store.CreateToolCall(persistCtx, s.sessionID, callID, name, args, perm, "running")
	case "tool.call_completed":
		callID, _ := ev.Data["call_id"].(string)
		status, _ := ev.Data["status"].(string)
		output, _ := ev.Data["output"].(string)
		truncated, _ := ev.Data["is_truncated"].(bool)
		dur, _ := ev.Data["duration_ms"].(int64)
		_ = s.rt.store.CompleteToolCall(persistCtx, s.sessionID, callID, status, output, truncated, int(dur))
	case "usage.updated":
		step, _ := ev.Data["step"].(int)
		pt, _ := ev.Data["prompt_tokens"].(int)
		ct, _ := ev.Data["completion_tokens"].(int)
		rt, _ := ev.Data["reasoning_tokens"].(int)
		tt, _ := ev.Data["total_tokens"].(int)
		saved, _ := ev.Data["saved_tokens"].(int)
		_ = s.rt.store.RecordUsage(persistCtx, s.sessionID, s.userID, s.modelID, step, model.Usage{
			PromptTokens:     pt,
			CompletionTokens: ct,
			ReasoningTokens:  rt,
			TotalTokens:      tt,
		}, saved)
	case "done":
		// Hold "done" until executeRun finishes persisting messages and final session status.
		return
	}
	s.rt.broker.Publish(s.sessionID, ev)
}

type runtimeGate struct {
	rt        *SessionRuntime
	sessionID string
}

func (g *runtimeGate) RequestToolApproval(ctx context.Context, req agent.ToolApprovalRequest) (bool, error) {
	return g.waitForDecision(ctx, "tool_call", map[string]any{
		"call_id":    req.CallID,
		"tool_name":  req.ToolName,
		"arguments":  json.RawMessage(req.Arguments),
		"permission": req.Permission,
	})
}

func (g *runtimeGate) RequestPlanApproval(ctx context.Context, planText string) (bool, error) {
	return g.waitForDecision(ctx, "plan", map[string]any{
		"plan_text": planText,
	})
}

func (g *runtimeGate) waitForDecision(ctx context.Context, approvalType string, payload map[string]any) (bool, error) {
	persistCtx := context.Background()
	_ = g.rt.store.UpdateSessionStatus(persistCtx, g.sessionID, "awaiting_approval", "")

	rec, err := g.rt.store.CreateApproval(persistCtx, g.sessionID, "", approvalType, payload)
	if err != nil {
		return false, err
	}

	ch := make(chan bool, 1)
	g.rt.mu.Lock()
	g.rt.approvals[rec.ID] = ch
	g.rt.mu.Unlock()

	defer func() {
		g.rt.mu.Lock()
		delete(g.rt.approvals, rec.ID)
		g.rt.mu.Unlock()
	}()

	eventPayload := map[string]any{
		"approval_id":   rec.ID,
		"approval_type": approvalType,
	}
	for k, v := range payload {
		eventPayload[k] = v
	}
	g.rt.broker.Publish(g.sessionID, agent.AgentEvent{Type: "approval.required", Data: eventPayload})

	select {
	case <-ctx.Done():
		_, _ = g.rt.store.ResolveApproval(persistCtx, rec.ID, g.sessionID, "rejected")
		return false, ctx.Err()
	case approved := <-ch:
		_ = g.rt.store.UpdateSessionStatus(persistCtx, g.sessionID, "running", "")
		return approved, nil
	}
}

func (r *SessionRuntime) resolveProvider(providerID, baseURL, apiFormat string) model.Provider {
	resolvedURL, resolvedFmt := model.ResolveProviderDefaults(providerID, baseURL, apiFormat)
	if resolvedFmt == "anthropic" {
		return model.NewAnthropicProvider(resolvedURL)
	}
	if resolvedURL != "" {
		return model.NewCustomOpenAICompatProvider(providerID, resolvedURL)
	}
	return r.providers[providerID]
}
