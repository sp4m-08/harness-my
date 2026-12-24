package model

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const anthropicVersion = "2023-06-01"

// AnthropicProvider implements Provider for Anthropic's /v1/messages streaming API.
type AnthropicProvider struct {
	name    string
	baseURL string
	client  *http.Client
}

func NewAnthropicProvider(baseURL string) *AnthropicProvider {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://api.anthropic.com/v1"
	}
	return &AnthropicProvider{
		name:    "anthropic",
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: 0},
	}
}

func (p *AnthropicProvider) Name() string { return p.name }

type anthropicRequest struct {
	Model       string             `json:"model"`
	MaxTokens   int                `json:"max_tokens"`
	System      string             `json:"system,omitempty"`
	Messages    []anthropicMessage `json:"messages"`
	Tools       []anthropicTool    `json:"tools,omitempty"`
	Stream      bool               `json:"stream"`
	Temperature *float64           `json:"temperature,omitempty"`
}

type anthropicMessage struct {
	Role    string                  `json:"role"`
	Content []anthropicContentBlock `json:"content"`
}

type anthropicContentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   string          `json:"content,omitempty"`
}

type anthropicTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	InputSchema map[string]any `json:"input_schema"`
}

func (p *AnthropicProvider) buildRequest(req ChatRequest) anthropicRequest {
	var sysParts []string
	var msgs []anthropicMessage

	appendMsg := func(role string, block anthropicContentBlock) {
		if len(msgs) > 0 && msgs[len(msgs)-1].Role == role {
			msgs[len(msgs)-1].Content = append(msgs[len(msgs)-1].Content, block)
			return
		}
		msgs = append(msgs, anthropicMessage{
			Role:    role,
			Content: []anthropicContentBlock{block},
		})
	}

	for _, m := range req.Messages {
		switch m.Role {
		case RoleSystem:
			if strings.TrimSpace(m.Content) != "" {
				sysParts = append(sysParts, m.Content)
			}
		case RoleUser:
			text := m.Content
			if text == "" {
				text = " "
			}
			appendMsg("user", anthropicContentBlock{Type: "text", Text: text})
		case RoleAssistant:
			if m.Content != "" {
				appendMsg("assistant", anthropicContentBlock{Type: "text", Text: m.Content})
			}
			for _, tc := range m.ToolCalls {
				rawIn := tc.Arguments
				if len(bytes.TrimSpace(rawIn)) == 0 {
					rawIn = json.RawMessage(`{}`)
				}
				appendMsg("assistant", anthropicContentBlock{
					Type:  "tool_use",
					ID:    tc.ID,
					Name:  tc.Name,
					Input: rawIn,
				})
			}
		case RoleTool:
			appendMsg("user", anthropicContentBlock{
				Type:      "tool_result",
				ToolUseID: m.ToolCallID,
				Content:   m.Content,
			})
		}
	}

	var tools []anthropicTool
	for _, t := range req.Tools {
		schema := t.Parameters
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		tools = append(tools, anthropicTool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: schema,
		})
	}

	maxTok := req.MaxTokens
	if maxTok <= 0 {
		maxTok = 4096
	}
	return anthropicRequest{
		Model:       req.Model,
		MaxTokens:   maxTok,
		System:      strings.Join(sysParts, "\n\n"),
		Messages:    msgs,
		Tools:       tools,
		Stream:      true,
		Temperature: req.Temperature,
	}
}

func (p *AnthropicProvider) StreamChat(ctx context.Context, apiKey string, req ChatRequest) (<-chan StreamEvent, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, &ProviderError{StatusCode: 401, Message: fmt.Sprintf("missing API key for provider %s", p.name), Retryable: false}
	}

	body, err := json.Marshal(p.buildRequest(req))
	if err != nil {
		return nil, fmt.Errorf("marshal anthropic request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create http request: %w", err)
	}
	httpReq.Header.Set("x-api-key", apiKey)
	httpReq.Header.Set("anthropic-version", anthropicVersion)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, &ProviderError{StatusCode: 0, Message: err.Error(), Retryable: ctx.Err() == nil}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		retryable := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return nil, &ProviderError{
			StatusCode: resp.StatusCode,
			Message:    strings.TrimSpace(string(raw)),
			Retryable:  retryable,
		}
	}

	ch := make(chan StreamEvent, 32)
	go p.readStream(ctx, resp.Body, ch)
	return ch, nil
}

func (p *AnthropicProvider) readStream(ctx context.Context, body io.ReadCloser, ch chan<- StreamEvent) {
	defer close(ch)
	defer body.Close()

	reader := bufio.NewReaderSize(body, 64*1024)
	activeBlocks := map[int]*partialToolCall{}
	var usage Usage
	stopReason := ""
	sentUsage := false

	for {
		if ctx.Err() != nil {
			ch <- StreamEvent{Type: EventError, Err: ctx.Err(), Retryable: false}
			return
		}

		line, err := reader.ReadString('\n')
		if line != "" {
			line = strings.TrimRight(line, "\r\n")
			if strings.HasPrefix(line, "data:") {
				data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
				var ev struct {
					Type    string `json:"type"`
					Index   int    `json:"index"`
					Message *struct {
						Usage *struct {
							InputTokens  int `json:"input_tokens"`
							OutputTokens int `json:"output_tokens"`
						} `json:"usage"`
					} `json:"message"`
					ContentBlock *struct {
						Type string `json:"type"`
						ID   string `json:"id"`
						Name string `json:"name"`
					} `json:"content_block"`
					Delta *struct {
						Type        string `json:"type"`
						Text        string `json:"text"`
						Thinking    string `json:"thinking"`
						PartialJSON string `json:"partial_json"`
						StopReason  string `json:"stop_reason"`
					} `json:"delta"`
					Usage *struct {
						OutputTokens int `json:"output_tokens"`
					} `json:"usage"`
					Error *struct {
						Message string `json:"message"`
					} `json:"error"`
				}
				if uErr := json.Unmarshal([]byte(data), &ev); uErr == nil {
					switch ev.Type {
					case "message_start":
						if ev.Message != nil && ev.Message.Usage != nil {
							usage.PromptTokens = ev.Message.Usage.InputTokens
							usage.CompletionTokens = ev.Message.Usage.OutputTokens
						}
					case "content_block_start":
						if ev.ContentBlock != nil && ev.ContentBlock.Type == "tool_use" {
							activeBlocks[ev.Index] = &partialToolCall{
								id:   ev.ContentBlock.ID,
								name: ev.ContentBlock.Name,
							}
						}
					case "content_block_delta":
						if ev.Delta != nil {
							switch ev.Delta.Type {
							case "text_delta":
								if ev.Delta.Text != "" {
									ch <- StreamEvent{Type: EventTextDelta, TextDelta: ev.Delta.Text}
								}
							case "thinking_delta":
								if ev.Delta.Thinking != "" {
									ch <- StreamEvent{Type: EventReasoningDelta, ReasoningDelta: ev.Delta.Thinking}
								}
							case "input_json_delta":
								if pt, ok := activeBlocks[ev.Index]; ok {
									pt.args.WriteString(ev.Delta.PartialJSON)
								}
							}
						}
					case "content_block_stop":
						if pt, ok := activeBlocks[ev.Index]; ok {
							delete(activeBlocks, ev.Index)
							rawArgs := strings.TrimSpace(pt.args.String())
							if rawArgs == "" {
								rawArgs = "{}"
							}
							ch <- StreamEvent{
								Type: EventToolCall,
								ToolCall: &ToolCall{
									ID:        pt.id,
									Name:      pt.name,
									Arguments: json.RawMessage(rawArgs),
								},
							}
						}
					case "message_delta":
						if ev.Delta != nil && ev.Delta.StopReason != "" {
							stopReason = ev.Delta.StopReason
						}
						if ev.Usage != nil {
							usage.CompletionTokens = ev.Usage.OutputTokens
						}
					case "message_stop":
						usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
						if !sentUsage && usage.TotalTokens > 0 {
							sentUsage = true
							uCopy := usage
							ch <- StreamEvent{Type: EventUsage, Usage: &uCopy}
						}
						ch <- StreamEvent{Type: EventDone, StopReason: stopReason}
						return
					case "error":
						msg := "anthropic stream error"
						if ev.Error != nil && ev.Error.Message != "" {
							msg = ev.Error.Message
						}
						ch <- StreamEvent{
							Type:      EventError,
							Err:       &ProviderError{StatusCode: 502, Message: msg, Retryable: true},
							Retryable: true,
						}
						return
					}
				}
			}
		}

		if err != nil {
			if err == io.EOF {
				usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
				if !sentUsage && usage.TotalTokens > 0 {
					uCopy := usage
					ch <- StreamEvent{Type: EventUsage, Usage: &uCopy}
				}
				ch <- StreamEvent{Type: EventDone, StopReason: stopReason}
				return
			}
			ch <- StreamEvent{Type: EventError, Err: err, Retryable: ctx.Err() == nil}
			return
		}
	}
}
