package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"harness_custom/internal/model"
)

var _ Repository = (*Store)(nil)

type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

type APIKeyMeta struct {
	Provider  string    `json:"provider"`
	BaseURL   string    `json:"base_url,omitempty"`
	APIFormat string    `json:"api_format"`
	KeyHint   string    `json:"key_hint"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Session struct {
	ID              string    `json:"id"`
	UserID          string    `json:"user_id"`
	Title           string    `json:"title"`
	Provider        string    `json:"provider"`
	ModelID         string    `json:"model_id"`
	Mode            string    `json:"mode"`
	ReasoningEffort string    `json:"reasoning_effort,omitempty"`
	PonytailLevel   string    `json:"ponytail_level"`
	AutoApprove     bool      `json:"auto_approve"`
	WorkspacePath   string    `json:"workspace_path"`
	ContainerID     string    `json:"container_id,omitempty"`
	Status          string    `json:"status"`
	Summary         string    `json:"summary,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type StoredMessage struct {
	ID               string           `json:"id"`
	SessionID        string           `json:"session_id"`
	Seq              int              `json:"seq"`
	Role             string           `json:"role"`
	Content          string           `json:"content"`
	ReasoningContent string           `json:"reasoning_content,omitempty"`
	ToolCalls        []model.ToolCall `json:"tool_calls,omitempty"`
	ToolCallID       string           `json:"tool_call_id,omitempty"`
	IsSummarised     bool             `json:"is_summarised"`
	CreatedAt        time.Time        `json:"created_at"`
}

type ToolCallRecord struct {
	ID              string          `json:"id"`
	SessionID       string          `json:"session_id"`
	CallID          string          `json:"call_id"`
	ToolName        string          `json:"tool_name"`
	ArgumentsJSON   json.RawMessage `json:"arguments"`
	PermissionLevel string          `json:"permission_level"`
	Status          string          `json:"status"`
	Output          string          `json:"output,omitempty"`
	IsTruncated     bool            `json:"is_truncated"`
	DurationMs      int             `json:"duration_ms,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
}

type ApprovalRecord struct {
	ID           string          `json:"id"`
	SessionID    string          `json:"session_id"`
	ToolCallID   string          `json:"tool_call_id,omitempty"`
	ApprovalType string          `json:"approval_type"`
	PayloadJSON  json.RawMessage `json:"payload"`
	Decision     string          `json:"decision"`
	CreatedAt    time.Time       `json:"created_at"`
}

type UsageTotals struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	ReasoningTokens  int `json:"reasoning_tokens"`
	TotalTokens      int `json:"total_tokens"`
	SavedTokens      int `json:"saved_tokens"`
}

func (s *Store) CreateUser(ctx context.Context, email, passwordHash string) (User, error) {
	var u User
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash)
		VALUES ($1, $2)
		RETURNING id, email, password_hash, created_at
	`, email, passwordHash).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.CreatedAt)
	return u, err
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (User, error) {
	var u User
	err := s.Pool.QueryRow(ctx, `
		SELECT id, email, password_hash, created_at
		FROM users
		WHERE email = $1
	`, email).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func (s *Store) GetUserByID(ctx context.Context, id string) (User, error) {
	var u User
	err := s.Pool.QueryRow(ctx, `
		SELECT id, email, password_hash, created_at
		FROM users
		WHERE id = $1
	`, id).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func (s *Store) UpsertAPIKey(ctx context.Context, userID, provider string, ciphertext, nonce []byte, hint, baseURL, apiFormat string) error {
	if apiFormat == "" {
		apiFormat = "openai"
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO api_keys (user_id, provider, encrypted_key, nonce, key_hint, base_url, api_format)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (user_id, provider)
		DO UPDATE SET encrypted_key = EXCLUDED.encrypted_key,
		              nonce = EXCLUDED.nonce,
		              key_hint = EXCLUDED.key_hint,
		              base_url = EXCLUDED.base_url,
		              api_format = EXCLUDED.api_format,
		              updated_at = now()
	`, userID, provider, ciphertext, nonce, hint, baseURL, apiFormat)
	return err
}

func (s *Store) ListAPIKeyMeta(ctx context.Context, userID string) ([]APIKeyMeta, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT provider, COALESCE(base_url, ''), COALESCE(NULLIF(api_format, ''), 'openai'), key_hint, updated_at
		FROM api_keys
		WHERE user_id = $1
		ORDER BY provider ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]APIKeyMeta, 0)
	for rows.Next() {
		var m APIKeyMeta
		if err := rows.Scan(&m.Provider, &m.BaseURL, &m.APIFormat, &m.KeyHint, &m.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) GetEncryptedAPIKey(ctx context.Context, userID, provider string) (ciphertext, nonce []byte, baseURL, apiFormat string, err error) {
	err = s.Pool.QueryRow(ctx, `
		SELECT encrypted_key, nonce, COALESCE(base_url, ''), COALESCE(NULLIF(api_format, ''), 'openai')
		FROM api_keys
		WHERE user_id = $1 AND provider = $2
	`, userID, provider).Scan(&ciphertext, &nonce, &baseURL, &apiFormat)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, "", "", ErrNotFound
	}
	return ciphertext, nonce, baseURL, apiFormat, err
}

func (s *Store) DeleteAPIKey(ctx context.Context, userID, provider string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM api_keys WHERE user_id = $1 AND provider = $2`, userID, provider)
	return err
}

func (s *Store) CreateSession(ctx context.Context, sess Session) (Session, error) {
	if sess.PonytailLevel == "" {
		sess.PonytailLevel = "full"
	}
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO sessions (id, user_id, title, provider, model_id, mode, reasoning_effort, ponytail_level, auto_approve, workspace_path, status)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, $10, $11)
		RETURNING id, user_id, title, provider, model_id, mode, COALESCE(reasoning_effort, ''), ponytail_level, auto_approve, workspace_path, COALESCE(container_id, ''), status, COALESCE(summary, ''), created_at, updated_at
	`, sess.ID, sess.UserID, sess.Title, sess.Provider, sess.ModelID, sess.Mode, sess.ReasoningEffort, sess.PonytailLevel, sess.AutoApprove, sess.WorkspacePath, sess.Status).
		Scan(&sess.ID, &sess.UserID, &sess.Title, &sess.Provider, &sess.ModelID, &sess.Mode, &sess.ReasoningEffort, &sess.PonytailLevel, &sess.AutoApprove, &sess.WorkspacePath, &sess.ContainerID, &sess.Status, &sess.Summary, &sess.CreatedAt, &sess.UpdatedAt)
	return sess, err
}

func (s *Store) ListSessions(ctx context.Context, userID string) ([]Session, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, user_id, title, provider, model_id, mode, COALESCE(reasoning_effort, ''), ponytail_level, auto_approve, workspace_path, COALESCE(container_id, ''), status, COALESCE(summary, ''), created_at, updated_at
		FROM sessions
		WHERE user_id = $1
		ORDER BY updated_at DESC
		LIMIT 50
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Session, 0)
	for rows.Next() {
		var item Session
		if err := rows.Scan(&item.ID, &item.UserID, &item.Title, &item.Provider, &item.ModelID, &item.Mode, &item.ReasoningEffort, &item.PonytailLevel, &item.AutoApprove, &item.WorkspacePath, &item.ContainerID, &item.Status, &item.Summary, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetSessionForUser(ctx context.Context, sessionID, userID string) (Session, error) {
	var item Session
	err := s.Pool.QueryRow(ctx, `
		SELECT id, user_id, title, provider, model_id, mode, COALESCE(reasoning_effort, ''), ponytail_level, auto_approve, workspace_path, COALESCE(container_id, ''), status, COALESCE(summary, ''), created_at, updated_at
		FROM sessions
		WHERE id = $1 AND user_id = $2
	`, sessionID, userID).Scan(&item.ID, &item.UserID, &item.Title, &item.Provider, &item.ModelID, &item.Mode, &item.ReasoningEffort, &item.PonytailLevel, &item.AutoApprove, &item.WorkspacePath, &item.ContainerID, &item.Status, &item.Summary, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	return item, err
}

func (s *Store) UpdateSessionSettings(ctx context.Context, sessionID, userID, title, provider, modelID, mode, effort, ponytailLevel string, autoApprove bool) (Session, error) {
	if ponytailLevel == "" {
		ponytailLevel = "full"
	}
	var item Session
	err := s.Pool.QueryRow(ctx, `
		UPDATE sessions
		SET title = $3,
		    provider = $4,
		    model_id = $5,
		    mode = $6,
		    reasoning_effort = NULLIF($7, ''),
		    ponytail_level = $8,
		    auto_approve = $9,
		    updated_at = now()
		WHERE id = $1 AND user_id = $2
		RETURNING id, user_id, title, provider, model_id, mode, COALESCE(reasoning_effort, ''), ponytail_level, auto_approve, workspace_path, COALESCE(container_id, ''), status, COALESCE(summary, ''), created_at, updated_at
	`, sessionID, userID, title, provider, modelID, mode, effort, ponytailLevel, autoApprove).
		Scan(&item.ID, &item.UserID, &item.Title, &item.Provider, &item.ModelID, &item.Mode, &item.ReasoningEffort, &item.PonytailLevel, &item.AutoApprove, &item.WorkspacePath, &item.ContainerID, &item.Status, &item.Summary, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	return item, err
}

func (s *Store) UpdateSessionStatus(ctx context.Context, sessionID, status, summary string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE sessions
		SET status = $2,
		    summary = CASE WHEN $3 <> '' THEN $3 ELSE summary END,
		    updated_at = now()
		WHERE id = $1
	`, sessionID, status, summary)
	return err
}

func (s *Store) ResetStaleSessions(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE sessions
		SET status = 'idle',
		    updated_at = now()
		WHERE status IN ('running', 'awaiting_approval')
	`)
	return err
}

func (s *Store) DeleteSession(ctx context.Context, sessionID, userID string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE id = $1 AND user_id = $2`, sessionID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) AppendMessage(ctx context.Context, sessionID string, msg model.Message) (StoredMessage, error) {
	var tcJSON []byte
	if len(msg.ToolCalls) > 0 {
		tcJSON, _ = json.Marshal(msg.ToolCalls)
	}
	var out StoredMessage
	var rawTC []byte
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO messages (session_id, seq, role, content, reasoning_content, tool_calls_json, tool_call_id)
		VALUES (
			$1,
			COALESCE((SELECT MAX(seq) + 1 FROM messages WHERE session_id = $1), 1),
			$2, $3, NULLIF($4, ''), $5, NULLIF($6, '')
		)
		RETURNING id, session_id, seq, role, content, COALESCE(reasoning_content, ''), tool_calls_json, COALESCE(tool_call_id, ''), is_summarised, created_at
	`, sessionID, string(msg.Role), msg.Content, msg.Reasoning, tcJSON, msg.ToolCallID).
		Scan(&out.ID, &out.SessionID, &out.Seq, &out.Role, &out.Content, &out.ReasoningContent, &rawTC, &out.ToolCallID, &out.IsSummarised, &out.CreatedAt)
	if err == nil && len(rawTC) > 0 {
		_ = json.Unmarshal(rawTC, &out.ToolCalls)
	}
	return out, err
}

func (s *Store) ListMessages(ctx context.Context, sessionID string) ([]StoredMessage, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, session_id, seq, role, content, COALESCE(reasoning_content, ''), tool_calls_json, COALESCE(tool_call_id, ''), is_summarised, created_at
		FROM messages
		WHERE session_id = $1
		ORDER BY seq ASC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]StoredMessage, 0)
	for rows.Next() {
		var item StoredMessage
		var rawTC []byte
		if err := rows.Scan(&item.ID, &item.SessionID, &item.Seq, &item.Role, &item.Content, &item.ReasoningContent, &rawTC, &item.ToolCallID, &item.IsSummarised, &item.CreatedAt); err != nil {
			return nil, err
		}
		if len(rawTC) > 0 {
			_ = json.Unmarshal(rawTC, &item.ToolCalls)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) CreateToolCall(ctx context.Context, sessionID, callID, toolName string, args json.RawMessage, perm, status string) (ToolCallRecord, error) {
	var rec ToolCallRecord
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO tool_calls (session_id, call_id, tool_name, arguments_json, permission_level, status)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, session_id, call_id, tool_name, arguments_json, permission_level, status, COALESCE(output, ''), is_truncated, COALESCE(duration_ms, 0), created_at
	`, sessionID, callID, toolName, []byte(args), perm, status).
		Scan(&rec.ID, &rec.SessionID, &rec.CallID, &rec.ToolName, &rec.ArgumentsJSON, &rec.PermissionLevel, &rec.Status, &rec.Output, &rec.IsTruncated, &rec.DurationMs, &rec.CreatedAt)
	return rec, err
}

func (s *Store) CompleteToolCall(ctx context.Context, sessionID, callID, status, output string, truncated bool, durationMs int) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE tool_calls
		SET status = $3,
		    output = $4,
		    is_truncated = $5,
		    duration_ms = $6,
		    completed_at = now()
		WHERE id = (
			SELECT id FROM tool_calls
			WHERE session_id = $1 AND call_id = $2
			ORDER BY created_at DESC
			LIMIT 1
		)
	`, sessionID, callID, status, output, truncated, durationMs)
	return err
}

func (s *Store) ListToolCalls(ctx context.Context, sessionID string) ([]ToolCallRecord, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, session_id, call_id, tool_name, arguments_json, permission_level, status, COALESCE(output, ''), is_truncated, COALESCE(duration_ms, 0), created_at
		FROM tool_calls
		WHERE session_id = $1
		ORDER BY created_at ASC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ToolCallRecord, 0)
	for rows.Next() {
		var rec ToolCallRecord
		if err := rows.Scan(&rec.ID, &rec.SessionID, &rec.CallID, &rec.ToolName, &rec.ArgumentsJSON, &rec.PermissionLevel, &rec.Status, &rec.Output, &rec.IsTruncated, &rec.DurationMs, &rec.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *Store) CreateApproval(ctx context.Context, sessionID, toolCallDBID, approvalType string, payload any) (ApprovalRecord, error) {
	raw, _ := json.Marshal(payload)
	var rec ApprovalRecord
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO approvals (session_id, tool_call_id, approval_type, payload_json, decision)
		VALUES ($1, NULLIF($2, '')::uuid, $3, $4, 'pending')
		RETURNING id, session_id, COALESCE(tool_call_id::text, ''), approval_type, payload_json, decision, created_at
	`, sessionID, toolCallDBID, approvalType, raw).
		Scan(&rec.ID, &rec.SessionID, &rec.ToolCallID, &rec.ApprovalType, &rec.PayloadJSON, &rec.Decision, &rec.CreatedAt)
	return rec, err
}

func (s *Store) ResolveApproval(ctx context.Context, approvalID, sessionID, decision string) (ApprovalRecord, error) {
	var rec ApprovalRecord
	err := s.Pool.QueryRow(ctx, `
		UPDATE approvals
		SET decision = $3,
		    decided_at = now()
		WHERE id = $1 AND session_id = $2
		RETURNING id, session_id, COALESCE(tool_call_id::text, ''), approval_type, payload_json, decision, created_at
	`, approvalID, sessionID, decision).
		Scan(&rec.ID, &rec.SessionID, &rec.ToolCallID, &rec.ApprovalType, &rec.PayloadJSON, &rec.Decision, &rec.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ApprovalRecord{}, ErrNotFound
	}
	return rec, err
}

func (s *Store) ListApprovals(ctx context.Context, sessionID string) ([]ApprovalRecord, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, session_id, COALESCE(tool_call_id::text, ''), approval_type, payload_json, decision, created_at
		FROM approvals
		WHERE session_id = $1
		ORDER BY created_at ASC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ApprovalRecord, 0)
	for rows.Next() {
		var rec ApprovalRecord
		if err := rows.Scan(&rec.ID, &rec.SessionID, &rec.ToolCallID, &rec.ApprovalType, &rec.PayloadJSON, &rec.Decision, &rec.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *Store) RecordUsage(ctx context.Context, sessionID, userID, modelID string, step int, u model.Usage, savedTokens int) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO usage (session_id, user_id, model_id, step_number, prompt_tokens, completion_tokens, reasoning_tokens, total_tokens, saved_tokens)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, sessionID, userID, modelID, step, u.PromptTokens, u.CompletionTokens, u.ReasoningTokens, u.TotalTokens, savedTokens)
	return err
}

func (s *Store) GetSessionUsage(ctx context.Context, sessionID string) (UsageTotals, error) {
	var out UsageTotals
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(prompt_tokens), 0),
		       COALESCE(SUM(completion_tokens), 0),
		       COALESCE(SUM(reasoning_tokens), 0),
		       COALESCE(SUM(total_tokens), 0),
		       COALESCE(MAX(saved_tokens), 0)
		FROM usage
		WHERE session_id = $1
	`, sessionID).Scan(&out.PromptTokens, &out.CompletionTokens, &out.ReasoningTokens, &out.TotalTokens, &out.SavedTokens)
	return out, err
}
