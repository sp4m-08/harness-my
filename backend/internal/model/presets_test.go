package model

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResolveProviderDefaultsNormalizesRootURLs(t *testing.T) {
	urlOut, fmtOut := ResolveProviderDefaults("opencode", "https://opencode.ai/", "openai")
	if urlOut != "https://opencode.ai/zen/v1" {
		t.Fatalf("expected https://opencode.ai/zen/v1, got %q", urlOut)
	}
	if fmtOut != "openai" {
		t.Fatalf("expected openai format, got %q", fmtOut)
	}

	urlOut2, _ := ResolveProviderDefaults("openrouter", "https://openrouter.ai", "")
	if urlOut2 != "https://openrouter.ai/api/v1" {
		t.Fatalf("expected https://openrouter.ai/api/v1, got %q", urlOut2)
	}
}

func TestFetchModelsHandlesHTMLAndJSON(t *testing.T) {
	htmlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><html><body>homepage</body></html>"))
	}))
	defer htmlSrv.Close()

	_, err := FetchModels(context.Background(), htmlSrv.URL, "sk-test", "openai")
	if err == nil || !strings.Contains(err.Error(), "returned HTML instead of JSON") {
		t.Fatalf("expected helpful HTML error, got %v", err)
	}

	jsonSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"big-pickle"},{"id":"mimo-v2.6-flash-free"}]}`))
	}))
	defer jsonSrv.Close()

	models, err := FetchModels(context.Background(), jsonSrv.URL, "sk-test", "openai")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(models) != 2 || models[0] != "big-pickle" || models[1] != "mimo-v2.6-flash-free" {
		t.Fatalf("unexpected models slice: %#v", models)
	}
}
