package model

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// ProviderPreset describes a known provider's default base URL and protocol format.
type ProviderPreset struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	DefaultBaseURL string `json:"default_base_url"`
	APIFormat      string `json:"api_format"` // "openai" | "anthropic"
	Placeholder    string `json:"placeholder"`
}

var BuiltinPresets = []ProviderPreset{
	{ID: "openrouter", Name: "OpenRouter", DefaultBaseURL: "https://openrouter.ai/api/v1", APIFormat: "openai", Placeholder: "sk-or-v1-..."},
	{ID: "openai", Name: "OpenAI", DefaultBaseURL: "https://api.openai.com/v1", APIFormat: "openai", Placeholder: "sk-proj-..."},
	{ID: "anthropic", Name: "Anthropic", DefaultBaseURL: "https://api.anthropic.com/v1", APIFormat: "anthropic", Placeholder: "sk-ant-..."},
	{ID: "opencode", Name: "OpenCode Zen", DefaultBaseURL: "https://opencode.ai/zen/v1", APIFormat: "openai", Placeholder: "sk-..."},
	{ID: "gemini", Name: "Google Gemini", DefaultBaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", APIFormat: "openai", Placeholder: "AIza..."},
	{ID: "groq", Name: "Groq", DefaultBaseURL: "https://api.groq.com/openai/v1", APIFormat: "openai", Placeholder: "gsk_..."},
	{ID: "deepseek", Name: "DeepSeek", DefaultBaseURL: "https://api.deepseek.com/v1", APIFormat: "openai", Placeholder: "sk-..."},
	{ID: "together", Name: "Together AI", DefaultBaseURL: "https://api.together.xyz/v1", APIFormat: "openai", Placeholder: "..."},
	{ID: "freebuff", Name: "Freebuff (Proxy)", DefaultBaseURL: "http://localhost:8080/v1", APIFormat: "openai", Placeholder: "sk-fb-..."},
	{ID: "ollama", Name: "Ollama (Local)", DefaultBaseURL: "http://localhost:11434/v1", APIFormat: "openai", Placeholder: "ollama"},
}

func FindPreset(providerID string) (ProviderPreset, bool) {
	id := strings.ToLower(strings.TrimSpace(providerID))
	for _, p := range BuiltinPresets {
		if p.ID == id {
			return p, true
		}
	}
	return ProviderPreset{}, false
}

// normalizeKnownBaseURL upgrades bare homepage URLs (e.g. https://opencode.ai/)
// to their API base path so users who paste a root domain don't hit HTML pages.
func normalizeKnownBaseURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Path != "" {
		return trimmed
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "opencode.ai", "www.opencode.ai":
		return "https://opencode.ai/zen/v1"
	case "openrouter.ai", "www.openrouter.ai":
		return "https://openrouter.ai/api/v1"
	case "api.openai.com":
		return "https://api.openai.com/v1"
	case "api.anthropic.com":
		return "https://api.anthropic.com/v1"
	case "api.groq.com":
		return "https://api.groq.com/openai/v1"
	case "api.deepseek.com":
		return "https://api.deepseek.com/v1"
	case "api.together.xyz":
		return "https://api.together.xyz/v1"
	default:
		return trimmed
	}
}

// ResolveProviderDefaults fills missing baseURL / apiFormat from known presets.
func ResolveProviderDefaults(providerID, baseURL, apiFormat string) (string, string) {
	p, ok := FindPreset(providerID)
	urlOut := normalizeKnownBaseURL(baseURL)
	if urlOut == "" && ok {
		urlOut = p.DefaultBaseURL
	}
	urlOut = strings.TrimRight(urlOut, "/")

	fmtOut := strings.ToLower(strings.TrimSpace(apiFormat))
	if fmtOut != "anthropic" && fmtOut != "openai" {
		if ok {
			fmtOut = p.APIFormat
		} else {
			fmtOut = "openai"
		}
	}
	return urlOut, fmtOut
}

// ValidateBaseURL verifies http/https scheme and guards against SSRF in multi-tenant cloud mode.
func ValidateBaseURL(rawURL string, allowPrivate bool) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("base_url must be a valid http:// or https:// URL")
	}
	if !allowPrivate {
		host := strings.ToLower(u.Hostname())
		if host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "0.0.0.0" {
			return "", fmt.Errorf("private/localhost provider URLs are disabled in cloud mode")
		}
		if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
			return "", fmt.Errorf("private/loopback IP provider URLs are disabled in cloud mode")
		}
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// FetchModels queries GET <baseURL>/models using the appropriate auth header.
func FetchModels(ctx context.Context, baseURL, apiKey, apiFormat string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	endpoint := strings.TrimRight(baseURL, "/") + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if strings.ToLower(apiFormat) == "anthropic" {
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", anthropicVersion)
	} else {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	trimmed := strings.TrimSpace(string(raw))
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.HasPrefix(trimmed, "<") || strings.Contains(ct, "text/html") {
		return nil, fmt.Errorf("%s returned HTML instead of JSON — check Base URL (e.g. OpenCode Zen uses https://opencode.ai/zen/v1)", endpoint)
	}

	var rawIDs []string
	var obj struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil && (len(obj.Data) > 0 || len(obj.Models) > 0 || strings.HasPrefix(trimmed, "{")) {
		for _, item := range obj.Data {
			rawIDs = append(rawIDs, item.ID)
		}
		for _, item := range obj.Models {
			if item.ID != "" {
				rawIDs = append(rawIDs, item.ID)
			} else if item.Name != "" {
				rawIDs = append(rawIDs, item.Name)
			}
		}
	} else {
		var arr []struct {
			ID string `json:"id"`
		}
		if err2 := json.Unmarshal(raw, &arr); err2 != nil {
			if err != nil {
				return nil, fmt.Errorf("parse models response from %s: %w", endpoint, err)
			}
			return nil, fmt.Errorf("parse models response from %s: %w", endpoint, err2)
		}
		for _, item := range arr {
			rawIDs = append(rawIDs, item.ID)
		}
	}

	seen := map[string]struct{}{}
	out := make([]string, 0, len(rawIDs))
	for _, rawID := range rawIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}
