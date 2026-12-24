package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"harness_custom/internal/model"
)

//go:embed sqlite_schema.sql
var sqliteSchemaSQL string

var _ Repository = (*SQLiteStore)(nil)

// SQLiteStore persists all harness tables locally using pure-Go SQLite.
type SQLiteStore struct {
	db *sql.DB
}

// OpenSQLite opens (or creates) a local SQLite database with WAL mode and foreign keys enabled.
func OpenSQLite(ctx context.Context, dbPath string) (*SQLiteStore, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create sqlite directory: %w", err)
		}
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite allows one writer at a time; a single pooled connection avoids SQLITE_BUSY under load.
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	for _, pragma := range []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
	} {
		if _, pErr := db.ExecContext(ctx, pragma); pErr != nil {
			_ = db.Close()
			return nil, fmt.Errorf("sqlite pragma %s: %w", pragma, pErr)
		}
	}
	if _, err := db.ExecContext(ctx, sqliteSchemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("apply sqlite schema: %w", err)
	}
	// Safely migrate pre-existing local SQLite databases missing provider config columns.
	for _, stmt := range []string{
		"ALTER TABLE api_keys ADD COLUMN base_url TEXT NOT NULL DEFAULT '';",
		"ALTER TABLE api_keys ADD COLUMN api_format TEXT NOT NULL DEFAULT 'openai';",
	} {
		if _, mErr := db.ExecContext(ctx, stmt); mErr != nil && !strings.Contains(strings.ToLower(mErr.Error()), "duplicate column") {
			_ = db.Close()
			return nil, fmt.Errorf("migrate sqlite api_keys: %w", mErr)
		}
	}
	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }
func (s *SQLiteStore) Close() {
	if s != nil && s.db != nil {
		_ = s.db.Close()
	}
}

func nowStr() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func parseTS(raw string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Now().UTC()
	}
	return t
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *SQLiteStore) CreateUser(ctx context.Context, email, passwordHash string) (User, error) {
	id := uuid.NewString()
	ts := nowStr()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO users (id, email, password_hash, created_at)
		VALUES (?, ?, ?, ?)
	`, id, email, passwordHash, ts)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return User{}, ErrDuplicate
		}
		return User{}, err
	}
	return User{ID: id, Email: email, PasswordHash: passwordHash, CreatedAt: parseTS(ts)}, nil
}

func (s *SQLiteStore) GetUserByEmail(ctx context.Context, email string) (User, error) {
	var u User
	var ts string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, email, password_hash, created_at
		FROM users
		WHERE email = ?
	`, email).Scan(&u.ID, &u.Email, &u.PasswordHash, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	u.CreatedAt = parseTS(ts)
	return u, err
}

func (s *SQLiteStore) GetUserByID(ctx context.Context, id string) (User, error) {
	var u User
	var ts string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, email, password_hash, created_at
		FROM users
		WHERE id = ?
	`, id).Scan(&u.ID, &u.Email, &u.PasswordHash, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	u.CreatedAt = parseTS(ts)
	return u, err
}

func (s *SQLiteStore) UpsertAPIKey(ctx context.Context, userID, provider string, ciphertext, nonce []byte, hint, baseURL, apiFormat string) error {
	if apiFormat == "" {
		apiFormat = "openai"
	}
	ts := nowStr()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO api_keys (id, user_id, provider, base_url, api_format, encrypted_key, nonce, key_hint, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, provider)
		DO UPDATE SET base_url = excluded.base_url,
		              api_format = excluded.api_format,
		              encrypted_key = excluded.encrypted_key,
		              nonce = excluded.nonce,
		              key_hint = excluded.key_hint,
		              updated_at = excluded.updated_at
	`, uuid.NewString(), userID, provider, baseURL, apiFormat, ciphertext, nonce, hint, ts, ts)
	return err
}

func (s *SQLiteStore) ListAPIKeyMeta(ctx context.Context, userID string) ([]APIKeyMeta, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT provider, COALESCE(base_url, ''), COALESCE(NULLIF(api_format, ''), 'openai'), key_hint, updated_at
		FROM api_keys
		WHERE user_id = ?
		ORDER BY provider ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]APIKeyMeta, 0)
	for rows.Next() {
		var m APIKeyMeta
		var ts string
		if err := rows.Scan(&m.Provider, &m.BaseURL, &m.APIFormat, &m.KeyHint, &ts); err != nil {
			return nil, err
		}
		m.UpdatedAt = parseTS(ts)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetEncryptedAPIKey(ctx context.Context, userID, provider string) (ciphertext, nonce []byte, baseURL, apiFormat string, err error) {
	err = s.db.QueryRowContext(ctx, `
		SELECT encrypted_key, nonce, COALESCE(base_url, ''), COALESCE(NULLIF(api_format, ''), 'openai')
		FROM api_keys
		WHERE user_id = ? AND provider = ?
	`, userID, provider).Scan(&ciphertext, &nonce, &baseURL, &apiFormat)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, "", "", ErrNotFound
	}
	return ciphertext, nonce, baseURL, apiFormat, err
}

func (s *SQLiteStore) DeleteAPIKey(ctx context.Context, userID, provider string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM api_keys WHERE user_id = ? AND provider = ?`, userID, provider)
	return err
}

func (s *SQLiteStore) CreateSession(ctx context.Context, sess Session) (Session, error) {
	if sess.ID == "" {
		sess.ID = uuid.NewString()
	}
	if sess.PonytailLevel == "" {
		sess.PonytailLevel = "full"
	}
	ts := nowStr()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (id, user_id, title, provider, model_id, mode, reasoning_effort, ponytail_level, auto_approve, workspace_path, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?)
	`, sess.ID, sess.UserID, sess.Title, sess.Provider, sess.ModelID, sess.Mode, sess.ReasoningEffort, sess.PonytailLevel, boolToInt(sess.AutoApprove), sess.WorkspacePath, sess.Status, ts, ts)
	if err != nil {
		return Session{}, err
	}
	sess.CreatedAt = parseTS(ts)
	sess.UpdatedAt = sess.CreatedAt
	return sess, nil
}

func scanSQLiteSession(scanner interface {
	Scan(dest ...any) error
}) (Session, error) {
	var item Session
	var autoInt int
	var createdTS, updatedTS string
	err := scanner.Scan(
		&item.ID, &item.UserID, &item.Title, &item.Provider, &item.ModelID,
		&item.Mode, &item.ReasoningEffort, &item.PonytailLevel, &autoInt,
		&item.WorkspacePath, &item.ContainerID, &item.Status, &item.Summary,
		&createdTS, &updatedTS,
	)
	item.AutoApprove = autoInt != 0
	item.CreatedAt = parseTS(createdTS)
	item.UpdatedAt = parseTS(updatedTS)
	return item, err
}

func (s *SQLiteStore) ListSessions(ctx context.Context, userID string) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, title, provider, model_id, mode, COALESCE(reasoning_effort, ''), ponytail_level, auto_approve, workspace_path, COALESCE(container_id, ''), status, COALESCE(summary, ''), created_at, updated_at
		FROM sessions
		WHERE user_id = ?
		ORDER BY updated_at DESC
		LIMIT 50
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Session, 0)
	for rows.Next() {
		item, err := scanSQLiteSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetSessionForUser(ctx context.Context, sessionID, userID string) (Session, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, title, provider, model_id, mode, COALESCE(reasoning_effort, ''), ponytail_level, auto_approve, workspace_path, COALESCE(container_id, ''), status, COALESCE(summary, ''), created_at, updated_at
		FROM sessions
		WHERE id = ? AND user_id = ?
	`, sessionID, userID)
	item, err := scanSQLiteSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	return item, err
}

func (s *SQLiteStore) UpdateSessionSettings(ctx context.Context, sessionID, userID, title, provider, modelID, mode, effort, ponytailLevel string, autoApprove bool) (Session, error) {
	if ponytailLevel == "" {
		ponytailLevel = "full"
	}
	ts := nowStr()
	res, err := s.db.ExecContext(ctx, `
		UPDATE sessions
		SET title = ?,
		    provider = ?,
		    model_id = ?,
		    mode = ?,
		    reasoning_effort = NULLIF(?, ''),
		    ponytail_level = ?,
		    auto_approve = ?,
		    updated_at = ?
		WHERE id = ? AND user_id = ?
	`, title, provider, modelID, mode, effort, ponytailLevel, boolToInt(autoApprove), ts, sessionID, userID)
	if err != nil {
		return Session{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Session{}, ErrNotFound
	}
	return s.GetSessionForUser(ctx, sessionID, userID)
}

func (s *SQLiteStore) UpdateSessionStatus(ctx context.Context, sessionID, status, summary string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE sessions
		SET status = ?,
		    summary = CASE WHEN ? <> '' THEN ? ELSE summary END,
		    updated_at = ?
		WHERE id = ?
	`, status, summary, summary, nowStr(), sessionID)
	return err
}

func (s *SQLiteStore) ResetStaleSessions(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE sessions
		SET status = 'idle',
		    updated_at = ?
		WHERE status IN ('running', 'awaiting_approval')
	`, nowStr())
	return err
}

func (s *SQLiteStore) DeleteSession(ctx context.Context, sessionID, userID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ? AND user_id = ?`, sessionID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) AppendMessage(ctx context.Context, sessionID string, msg model.Message) (StoredMessage, error) {
	var tcJSON sql.NullString
	if len(msg.ToolCalls) > 0 {
		raw, _ := json.Marshal(msg.ToolCalls)
		tcJSON = sql.NullString{String: string(raw), Valid: true}
	}
	id := uuid.NewString()
	ts := nowStr()
	var seq int
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq) + 1, 1) FROM messages WHERE session_id = ?`, sessionID).Scan(&seq); err != nil {
		return StoredMessage{}, err
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO messages (id, session_id, seq, role, content, reasoning_content, tool_calls_json, tool_call_id, created_at)
		VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?)
	`, id, sessionID, seq, string(msg.Role), msg.Content, msg.Reasoning, tcJSON, msg.ToolCallID, ts)
	if err != nil {
		return StoredMessage{}, err
	}
	return StoredMessage{
		ID:               id,
		SessionID:        sessionID,
		Seq:              seq,
		Role:             string(msg.Role),
		Content:          msg.Content,
		ReasoningContent: msg.Reasoning,
		ToolCalls:        msg.ToolCalls,
		ToolCallID:       msg.ToolCallID,
		CreatedAt:        parseTS(ts),
	}, nil
}

func (s *SQLiteStore) ListMessages(ctx context.Context, sessionID string) ([]StoredMessage, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, seq, role, content, COALESCE(reasoning_content, ''), COALESCE(tool_calls_json, ''), COALESCE(tool_call_id, ''), is_summarised, created_at
		FROM messages
		WHERE session_id = ?
		ORDER BY seq ASC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]StoredMessage, 0)
	for rows.Next() {
		var item StoredMessage
		var rawTC, ts string
		var sumInt int
		if err := rows.Scan(&item.ID, &item.SessionID, &item.Seq, &item.Role, &item.Content, &item.ReasoningContent, &rawTC, &item.ToolCallID, &sumInt, &ts); err != nil {
			return nil, err
		}
		item.IsSummarised = sumInt != 0
		item.CreatedAt = parseTS(ts)
		if rawTC != "" {
			_ = json.Unmarshal([]byte(rawTC), &item.ToolCalls)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) CreateToolCall(ctx context.Context, sessionID, callID, toolName string, args json.RawMessage, perm, status string) (ToolCallRecord, error) {
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	id := uuid.NewString()
	ts := nowStr()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO tool_calls (id, session_id, call_id, tool_name, arguments_json, permission_level, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, id, sessionID, callID, toolName, string(args), perm, status, ts)
	if err != nil {
		return ToolCallRecord{}, err
	}
	return ToolCallRecord{
		ID:              id,
		SessionID:       sessionID,
		CallID:          callID,
		ToolName:        toolName,
		ArgumentsJSON:   args,
		PermissionLevel: perm,
		Status:          status,
		CreatedAt:       parseTS(ts),
	}, nil
}

func (s *SQLiteStore) CompleteToolCall(ctx context.Context, sessionID, callID, status, output string, truncated bool, durationMs int) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE tool_calls
		SET status = ?,
		    output = ?,
		    is_truncated = ?,
		    duration_ms = ?,
		    completed_at = ?
		WHERE id = (
			SELECT id FROM tool_calls
			WHERE session_id = ? AND call_id = ?
			ORDER BY created_at DESC
			LIMIT 1
		)
	`, status, output, boolToInt(truncated), durationMs, nowStr(), sessionID, callID)
	return err
}

func (s *SQLiteStore) ListToolCalls(ctx context.Context, sessionID string) ([]ToolCallRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, call_id, tool_name, arguments_json, permission_level, status, COALESCE(output, ''), is_truncated, COALESCE(duration_ms, 0), created_at
		FROM tool_calls
		WHERE session_id = ?
		ORDER BY created_at ASC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ToolCallRecord, 0)
	for rows.Next() {
		var rec ToolCallRecord
		var rawArgs, ts string
		var truncInt int
		if err := rows.Scan(&rec.ID, &rec.SessionID, &rec.CallID, &rec.ToolName, &rawArgs, &rec.PermissionLevel, &rec.Status, &rec.Output, &truncInt, &rec.DurationMs, &ts); err != nil {
			return nil, err
		}
		rec.ArgumentsJSON = json.RawMessage(rawArgs)
		rec.IsTruncated = truncInt != 0
		rec.CreatedAt = parseTS(ts)
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) CreateApproval(ctx context.Context, sessionID, toolCallDBID, approvalType string, payload any) (ApprovalRecord, error) {
	raw, _ := json.Marshal(payload)
	id := uuid.NewString()
	ts := nowStr()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO approvals (id, session_id, tool_call_id, approval_type, payload_json, decision, created_at)
		VALUES (?, ?, NULLIF(?, ''), ?, ?, 'pending', ?)
	`, id, sessionID, toolCallDBID, approvalType, string(raw), ts)
	if err != nil {
		return ApprovalRecord{}, err
	}
	return ApprovalRecord{
		ID:           id,
		SessionID:    sessionID,
		ToolCallID:   toolCallDBID,
		ApprovalType: approvalType,
		PayloadJSON:  raw,
		Decision:     "pending",
		CreatedAt:    parseTS(ts),
	}, nil
}

func (s *SQLiteStore) ResolveApproval(ctx context.Context, approvalID, sessionID, decision string) (ApprovalRecord, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE approvals
		SET decision = ?,
		    decided_at = ?
		WHERE id = ? AND session_id = ?
	`, decision, nowStr(), approvalID, sessionID)
	if err != nil {
		return ApprovalRecord{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ApprovalRecord{}, ErrNotFound
	}
	var rec ApprovalRecord
	var rawPayload, ts string
	err = s.db.QueryRowContext(ctx, `
		SELECT id, session_id, COALESCE(tool_call_id, ''), approval_type, payload_json, decision, created_at
		FROM approvals
		WHERE id = ? AND session_id = ?
	`, approvalID, sessionID).Scan(&rec.ID, &rec.SessionID, &rec.ToolCallID, &rec.ApprovalType, &rawPayload, &rec.Decision, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		return ApprovalRecord{}, ErrNotFound
	}
	rec.PayloadJSON = json.RawMessage(rawPayload)
	rec.CreatedAt = parseTS(ts)
	return rec, err
}

func (s *SQLiteStore) ListApprovals(ctx context.Context, sessionID string) ([]ApprovalRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, COALESCE(tool_call_id, ''), approval_type, payload_json, decision, created_at
		FROM approvals
		WHERE session_id = ?
		ORDER BY created_at ASC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ApprovalRecord, 0)
	for rows.Next() {
		var rec ApprovalRecord
		var rawPayload, ts string
		if err := rows.Scan(&rec.ID, &rec.SessionID, &rec.ToolCallID, &rec.ApprovalType, &rawPayload, &rec.Decision, &ts); err != nil {
			return nil, err
		}
		rec.PayloadJSON = json.RawMessage(rawPayload)
		rec.CreatedAt = parseTS(ts)
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) RecordUsage(ctx context.Context, sessionID, userID, modelID string, step int, u model.Usage, savedTokens int) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO usage (id, session_id, user_id, model_id, step_number, prompt_tokens, completion_tokens, reasoning_tokens, total_tokens, saved_tokens, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, uuid.NewString(), sessionID, userID, modelID, step, u.PromptTokens, u.CompletionTokens, u.ReasoningTokens, u.TotalTokens, savedTokens, nowStr())
	return err
}

func (s *SQLiteStore) GetSessionUsage(ctx context.Context, sessionID string) (UsageTotals, error) {
	var out UsageTotals
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(prompt_tokens), 0),
		       COALESCE(SUM(completion_tokens), 0),
		       COALESCE(SUM(reasoning_tokens), 0),
		       COALESCE(SUM(total_tokens), 0),
		       COALESCE(MAX(saved_tokens), 0)
		FROM usage
		WHERE session_id = ?
	`, sessionID).Scan(&out.PromptTokens, &out.CompletionTokens, &out.ReasoningTokens, &out.TotalTokens, &out.SavedTokens)
	return out, err
}
