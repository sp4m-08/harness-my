package model

import (
	"context"
	"encoding/json"
	"fmt"
)

// Role represents the normalized speaker role across all model providers.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// ToolCall represents a single model-requested tool invocation.
type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// ToolSpec defines a tool exposed to the model in JSON Schema format.
type ToolSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// Message is the internal provider-agnostic conversation message.
type Message struct {
	Role             Role            `json:"role"`
	Content          string          `json:"content"`
	Reasoning        string          `json:"reasoning,omitempty"`
	ReasoningDetails json.RawMessage `json:"reasoning_details,omitempty"`
	ToolCalls        []ToolCall      `json:"tool_calls,omitempty"`
	ToolCallID       string          `json:"tool_call_id,omitempty"`
}

// Usage tracks token consumption for a single model response.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	ReasoningTokens  int `json:"reasoning_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChatRequest is the provider-agnostic input to StreamChat.
type ChatRequest struct {
	Model           string     `json:"model"`
	FallbackModels  []string   `json:"fallback_models,omitempty"`
	Messages        []Message  `json:"messages"`
	Tools           []ToolSpec `json:"tools,omitempty"`
	ReasoningEffort string     `json:"reasoning_effort,omitempty"`
	Temperature     *float64   `json:"temperature,omitempty"`
	MaxTokens       int        `json:"max_tokens,omitempty"`
}

// StreamEventType enumerates events emitted by a Provider stream.
type StreamEventType string

const (
	EventTextDelta      StreamEventType = "text_delta"
	EventReasoningDelta StreamEventType = "reasoning_delta"
	EventToolCall       StreamEventType = "tool_call"
	EventUsage          StreamEventType = "usage"
	EventDone           StreamEventType = "done"
	EventError          StreamEventType = "error"
)

// StreamEvent is a single streamed item from a Provider.
type StreamEvent struct {
	Type             StreamEventType
	TextDelta        string
	ReasoningDelta   string
	ReasoningDetails json.RawMessage
	ToolCall         *ToolCall
	Usage            *Usage
	StopReason       string
	Err              error
	Retryable        bool
}

// ProviderError represents a structured HTTP/API error returned by a model provider.
type ProviderError struct {
	StatusCode int
	Message    string
	Retryable  bool
}

func (e *ProviderError) Error() string {
	return fmt.Sprintf("provider error (status %d): %s", e.StatusCode, e.Message)
}

// Provider abstracts LLM backends (OpenRouter, OpenAI-compatible, or test fakes).
type Provider interface {
	Name() string
	StreamChat(ctx context.Context, apiKey string, req ChatRequest) (<-chan StreamEvent, error)
}
