package config

import (
	"embed"
	"encoding/json"
	"fmt"
)

//go:embed registry.json
var registryFS embed.FS

// ModelSpec describes a model's capabilities so the UI and agent loop know
// whether it supports tool calling, reasoning effort, and its context window.
type ModelSpec struct {
	ID                string   `json:"id"`
	Provider          string   `json:"provider"`
	DisplayName       string   `json:"display_name"`
	Tier              string   `json:"tier"` // "free" or "paid"
	ContextWindow     int      `json:"context_window"`
	SupportsTools     bool     `json:"supports_tools"`
	SupportsReasoning bool     `json:"supports_reasoning"`
	ReasoningEfforts  []string `json:"reasoning_efforts,omitempty"`
	FallbackModels    []string `json:"fallback_models,omitempty"`
}

// ModeSpec defines server-side mode capabilities and approval rules.
type ModeSpec struct {
	Name                string   `json:"name"`
	Description         string   `json:"description"`
	AllowedPermissions  []string `json:"allowed_permissions"`
	RequireApprovalFor  []string `json:"require_approval_for"`
	RequirePlanApproval bool     `json:"require_plan_approval"`
	SystemHint          string   `json:"system_hint"`
}

// Registry holds the configured models and modes.
type Registry struct {
	Models []ModelSpec `json:"models"`
	Modes  []ModeSpec  `json:"modes"`
}

// LoadRegistry loads the embedded model and mode configuration.
func LoadRegistry() (Registry, error) {
	raw, err := registryFS.ReadFile("registry.json")
	if err != nil {
		return Registry{}, fmt.Errorf("read embedded registry: %w", err)
	}
	var reg Registry
	if err := json.Unmarshal(raw, &reg); err != nil {
		return Registry{}, fmt.Errorf("parse registry.json: %w", err)
	}
	return reg, nil
}

// FindModel looks up a model by provider and ID (or ID alone when provider is empty).
func (r Registry) FindModel(provider, modelID string) (ModelSpec, bool) {
	for _, m := range r.Models {
		if m.ID == modelID && (provider == "" || m.Provider == provider) {
			return m, true
		}
	}
	return ModelSpec{}, false
}

// FindMode looks up a mode configuration by name.
func (r Registry) FindMode(name string) (ModeSpec, bool) {
	for _, m := range r.Modes {
		if m.Name == name {
			return m, true
		}
	}
	return ModeSpec{}, false
}
