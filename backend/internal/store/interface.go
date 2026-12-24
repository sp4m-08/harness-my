package store

import (
	"context"
	"encoding/json"
	"errors"

	"harness_custom/internal/model"
)

var (
	ErrNotFound  = errors.New("record not found")
	ErrDuplicate = errors.New("duplicate record")
)

// Repository abstracts persistence so the harness can run on either Neon Postgres
// (server mode) or embedded SQLite (local desktop mode).
type Repository interface {
	Ping(ctx context.Context) error
	Close()

	CreateUser(ctx context.Context, email, passwordHash string) (User, error)
	GetUserByEmail(ctx context.Context, email string) (User, error)
	GetUserByID(ctx context.Context, id string) (User, error)

	UpsertAPIKey(ctx context.Context, userID, provider string, ciphertext, nonce []byte, hint, baseURL, apiFormat string) error
	ListAPIKeyMeta(ctx context.Context, userID string) ([]APIKeyMeta, error)
	GetEncryptedAPIKey(ctx context.Context, userID, provider string) (ciphertext, nonce []byte, baseURL, apiFormat string, err error)
	DeleteAPIKey(ctx context.Context, userID, provider string) error

	CreateSession(ctx context.Context, sess Session) (Session, error)
	ListSessions(ctx context.Context, userID string) ([]Session, error)
	GetSessionForUser(ctx context.Context, sessionID, userID string) (Session, error)
	UpdateSessionSettings(ctx context.Context, sessionID, userID, title, provider, modelID, mode, effort, ponytailLevel string, autoApprove bool) (Session, error)
	UpdateSessionStatus(ctx context.Context, sessionID, status, summary string) error
	ResetStaleSessions(ctx context.Context) error
	DeleteSession(ctx context.Context, sessionID, userID string) error

	AppendMessage(ctx context.Context, sessionID string, msg model.Message) (StoredMessage, error)
	ListMessages(ctx context.Context, sessionID string) ([]StoredMessage, error)

	CreateToolCall(ctx context.Context, sessionID, callID, toolName string, args json.RawMessage, perm, status string) (ToolCallRecord, error)
	CompleteToolCall(ctx context.Context, sessionID, callID, status, output string, truncated bool, durationMs int) error
	ListToolCalls(ctx context.Context, sessionID string) ([]ToolCallRecord, error)

	CreateApproval(ctx context.Context, sessionID, toolCallDBID, approvalType string, payload any) (ApprovalRecord, error)
	ResolveApproval(ctx context.Context, approvalID, sessionID, decision string) (ApprovalRecord, error)
	ListApprovals(ctx context.Context, sessionID string) ([]ApprovalRecord, error)

	RecordUsage(ctx context.Context, sessionID, userID, modelID string, step int, u model.Usage, savedTokens int) error
	GetSessionUsage(ctx context.Context, sessionID string) (UsageTotals, error)
}
