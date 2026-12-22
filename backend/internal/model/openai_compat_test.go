package model

import (
	"testing"
)

func TestOpenRouterBuildRequestCapsFallbackModelsAtThree(t *testing.T) {
	p := NewOpenRouterProvider("https://openrouter.ai/api/v1")
	built := p.buildRequest(ChatRequest{
		Model:          "google/gemma-4-31b-it:free",
		FallbackModels: []string{"m1", "m2", "m3", "m4"},
		Messages:       []Message{{Role: RoleUser, Content: "hi"}},
	})
	if len(built.Models) != 3 {
		t.Fatalf("expected OpenRouter models array capped at 3, got %d (%v)", len(built.Models), built.Models)
	}
}
