package model

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// OpenAICompatProvider implements Provider for OpenRouter and OpenAI-compatible APIs.
type OpenAICompatProvider struct {
	name          string
	baseURL       string
	isOpenRouter  bool
	client        *http.Client
	referer       string
	appTitle      string
}

// NewOpenRouterProvider returns a Provider targeting OpenRouter's chat completions API.
func NewOpenRouterProvider(baseURL string) *OpenAICompatProvider {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://openrouter.ai/api/v1"
	}
	return &OpenAICompatProvider{
		name:         "openrouter",
		baseURL:      strings.TrimRight(baseURL, "/"),
		isOpenRouter: true,
		client:       &http.Client{Timeout: 0}, // Rely on ctx cancellation / response timeouts.
		referer:      "https://localhost",
		appTitle:     "harness-custom",
	}
}

// NewOpenAIProvider returns a Provider targeting an OpenAI-compatible chat completions API.
func NewOpenAIProvider(baseURL string) *OpenAICompatProvider {
	return NewCustomOpenAICompatProvider("openai", baseURL)
}

// NewCustomOpenAICompatProvider returns a Provider targeting any OpenAI-compatible endpoint.
func NewCustomOpenAICompatProvider(name, baseURL string) *OpenAICompatProvider {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://api.openai.com/v1"
	}
	return &OpenAICompatProvider{
		name:         name,
		baseURL:      strings.TrimRight(baseURL, "/"),
		isOpenRouter: name == "openrouter" || strings.Contains(strings.ToLower(baseURL), "openrouter.ai"),
		client:       &http.Client{Timeout: 0},
	}
}

func (p *OpenAICompatProvider) Name() string {
	return p.name
}

type apiChatRequest struct {
	Model           string          `json:"model"`
	Models          []string        `json:"models,omitempty"`
	Messages        []apiMessage    `json:"messages"`
	Tools           []apiTool       `json:"tools,omitempty"`
	Stream          bool            `json:"stream"`
	StreamOptions   *streamOptions  `json:"stream_options,omitempty"`
	Temperature     *float64        `json:"temperature,omitempty"`
	MaxTokens       int             `json:"max_tokens,omitempty"`
	Reasoning       *openRouterReas `json:"reasoning,omitempty"`
	ReasoningEffort string          `json:"reasoning_effort,omitempty"`
}

type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type openRouterReas struct {
	Effort string `json:"effort"`
}

type apiMessage struct {
	Role             string          `json:"role"`
	Content          string          `json:"content"`
	Reasoning        string          `json:"reasoning,omitempty"`
	ReasoningDetails json.RawMessage `json:"reasoning_details,omitempty"`
	ToolCalls        []apiToolCall   `json:"tool_calls,omitempty"`
	ToolCallID       string          `json:"tool_call_id,omitempty"`
}

type apiTool struct {
	Type     string          `json:"type"`
	Function apiToolFunction `json:"function"`
}

type apiToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type apiToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Content          string          `json:"content"`
			Reasoning        string          `json:"reasoning"`
			ReasoningContent string          `json:"reasoning_content"`
			ReasoningDetails json.RawMessage `json:"reasoning_details"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens            int `json:"prompt_tokens"`
		CompletionTokens        int `json:"completion_tokens"`
		TotalTokens             int `json:"total_tokens"`
		CompletionTokensDetails *struct {
			ReasoningTokens int `json:"reasoning_tokens"`
		} `json:"completion_tokens_details"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Code    any    `json:"code"`
	} `json:"error"`
}

func (p *OpenAICompatProvider) StreamChat(ctx context.Context, apiKey string, req ChatRequest) (<-chan StreamEvent, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, &ProviderError{StatusCode: 401, Message: fmt.Sprintf("missing API key for provider %s", p.name), Retryable: false}
	}

	payload := p.buildRequest(req)
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal chat request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create http request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if p.isOpenRouter {
		httpReq.Header.Set("HTTP-Referer", p.referer)
		httpReq.Header.Set("X-Title", p.appTitle)
	}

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

func (p *OpenAICompatProvider) buildRequest(req ChatRequest) apiChatRequest {
	msgs := make([]apiMessage, 0, len(req.Messages))
	for _, m := range req.Messages {
		am := apiMessage{
			Role:       string(m.Role),
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
		}
		if p.isOpenRouter && m.Role == RoleAssistant && len(m.ToolCalls) > 0 {
			am.Reasoning = m.Reasoning
			am.ReasoningDetails = m.ReasoningDetails
		}
		for _, tc := range m.ToolCalls {
			var tcPayload apiToolCall
			tcPayload.ID = tc.ID
			tcPayload.Type = "function"
			tcPayload.Function.Name = tc.Name
			tcPayload.Function.Arguments = string(tc.Arguments)
			am.ToolCalls = append(am.ToolCalls, tcPayload)
		}
		msgs = append(msgs, am)
	}

	tools := make([]apiTool, 0, len(req.Tools))
	for _, t := range req.Tools {
		tools = append(tools, apiTool{
			Type: "function",
			Function: apiToolFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.Parameters,
			},
		})
	}

	out := apiChatRequest{
		Model:         req.Model,
		Messages:      msgs,
		Tools:         tools,
		Stream:        true,
		StreamOptions: &streamOptions{IncludeUsage: true},
		Temperature:   req.Temperature,
		MaxTokens:     req.MaxTokens,
	}
	if p.isOpenRouter && len(req.FallbackModels) > 1 {
		models := req.FallbackModels
		if len(models) > 3 {
			models = models[:3]
		}
		out.Models = models
	}

	if eff := strings.TrimSpace(req.ReasoningEffort); eff != "" {
		if p.isOpenRouter {
			out.Reasoning = &openRouterReas{Effort: eff}
		} else {
			out.ReasoningEffort = eff
		}
	}
	return out
}

type partialToolCall struct {
	id   string
	name string
	args strings.Builder
}

func (p *OpenAICompatProvider) readStream(ctx context.Context, body io.ReadCloser, ch chan<- StreamEvent) {
	defer close(ch)
	defer body.Close()

	reader := bufio.NewReaderSize(body, 64*1024)
	partialTools := map[int]*partialToolCall{}
	finishReason := ""
	flushedTools := false

	flushTools := func() {
		if flushedTools || len(partialTools) == 0 {
			return
		}
		flushedTools = true
		indices := make([]int, 0, len(partialTools))
		for idx := range partialTools {
			indices = append(indices, idx)
		}
		sort.Ints(indices)
		for _, idx := range indices {
			pt := partialTools[idx]
			rawArgs := strings.TrimSpace(pt.args.String())
			if rawArgs == "" {
				rawArgs = "{}"
			}
			id := pt.id
			if id == "" {
				id = fmt.Sprintf("call_%d_%d", time.Now().UnixNano(), idx)
			}
			ch <- StreamEvent{
				Type: EventToolCall,
				ToolCall: &ToolCall{
					ID:        id,
					Name:      pt.name,
					Arguments: json.RawMessage(rawArgs),
				},
			}
		}
	}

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
				if data == "[DONE]" {
					flushTools()
					ch <- StreamEvent{Type: EventDone, StopReason: finishReason}
					return
				}

				var chunk streamChunk
				if uErr := json.Unmarshal([]byte(data), &chunk); uErr == nil {
					if chunk.Error != nil && chunk.Error.Message != "" {
						ch <- StreamEvent{
							Type:      EventError,
							Err:       &ProviderError{StatusCode: 502, Message: chunk.Error.Message, Retryable: true},
							Retryable: true,
						}
						return
					}

					if chunk.Usage != nil {
						reas := 0
						if chunk.Usage.CompletionTokensDetails != nil {
							reas = chunk.Usage.CompletionTokensDetails.ReasoningTokens
						}
						ch <- StreamEvent{
							Type: EventUsage,
							Usage: &Usage{
								PromptTokens:     chunk.Usage.PromptTokens,
								CompletionTokens: chunk.Usage.CompletionTokens,
								ReasoningTokens:  reas,
								TotalTokens:      chunk.Usage.TotalTokens,
							},
						}
					}

					for _, choice := range chunk.Choices {
						if choice.FinishReason != "" {
							finishReason = choice.FinishReason
						}
						if choice.Delta.Reasoning != "" {
							ch <- StreamEvent{Type: EventReasoningDelta, ReasoningDelta: choice.Delta.Reasoning, ReasoningDetails: choice.Delta.ReasoningDetails}
						} else if choice.Delta.ReasoningContent != "" {
							ch <- StreamEvent{Type: EventReasoningDelta, ReasoningDelta: choice.Delta.ReasoningContent, ReasoningDetails: choice.Delta.ReasoningDetails}
						} else if len(choice.Delta.ReasoningDetails) > 0 {
							ch <- StreamEvent{Type: EventReasoningDelta, ReasoningDetails: choice.Delta.ReasoningDetails}
						}
						if choice.Delta.Content != "" {
							ch <- StreamEvent{Type: EventTextDelta, TextDelta: choice.Delta.Content}
						}
						for _, tc := range choice.Delta.ToolCalls {
							pt, ok := partialTools[tc.Index]
							if !ok {
								pt = &partialToolCall{}
								partialTools[tc.Index] = pt
							}
							if tc.ID != "" {
								pt.id = tc.ID
							}
							if tc.Function.Name != "" {
								pt.name = tc.Function.Name
							}
							if tc.Function.Arguments != "" {
								pt.args.WriteString(tc.Function.Arguments)
							}
						}
					}
				}
			}
		}

		if err != nil {
			if err == io.EOF {
				flushTools()
				ch <- StreamEvent{Type: EventDone, StopReason: finishReason}
				return
			}
			ch <- StreamEvent{Type: EventError, Err: err, Retryable: ctx.Err() == nil}
			return
		}
	}
}
