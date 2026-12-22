package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"harness_custom/internal/model"
	"harness_custom/internal/sandbox"
)

// PermissionLevel classifies tool risk for mode enforcement and approvals.
type PermissionLevel string

const (
	PermRead    PermissionLevel = "read"
	PermWrite   PermissionLevel = "write"
	PermExecute PermissionLevel = "execute"
)

// ExecutionContext provides isolated session resources to a tool handler.
type ExecutionContext struct {
	SessionID     string
	WorkspaceRoot string
	Sandbox       sandbox.Sandbox
}

// Result holds normalized tool output and metadata.
type Result struct {
	Output       string
	IsTruncated  bool
	ChangedPaths []string
	SavedTokens  int
}

// Tool defines a callable capability exposed to the model.
type Tool interface {
	Name() string
	Description() string
	Schema() map[string]any
	Permission() PermissionLevel
	Execute(ctx context.Context, execCtx ExecutionContext, args json.RawMessage) (Result, error)
}

// Registry stores tools by name and filters definitions by allowed permissions.
type Registry struct {
	tools map[string]Tool
}

func NewRegistry(items ...Tool) *Registry {
	m := make(map[string]Tool, len(items))
	for _, t := range items {
		m[t.Name()] = t
	}
	return &Registry{tools: m}
}

func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

// SpecsForPermissions exports JSON schemas only for tools allowed in the active mode.
func (r *Registry) SpecsForPermissions(allowed func(string) bool) []model.ToolSpec {
	names := make([]string, 0, len(r.tools))
	for name := range r.tools {
		names = append(names, name)
	}
	sort.Strings(names)

	specs := make([]model.ToolSpec, 0, len(names))
	for _, name := range names {
		t := r.tools[name]
		if allowed != nil && !allowed(string(t.Permission())) {
			continue
		}
		specs = append(specs, model.ToolSpec{
			Name:        t.Name(),
			Description: t.Description(),
			Parameters:  t.Schema(),
		})
	}
	return specs
}

const MaxToolOutputChars = 12000

// TruncateOutput bounds large tool outputs to protect the model's context window.
func TruncateOutput(s string, maxChars int) (string, bool) {
	if maxChars <= 0 {
		maxChars = MaxToolOutputChars
	}
	if len(s) <= maxChars {
		return s, false
	}
	head := maxChars * 2 / 3
	tail := maxChars / 3
	omitted := len(s) - head - tail
	return fmt.Sprintf("%s\n\n... [truncated %d characters] ...\n\n%s", s[:head], omitted, s[len(s)-tail:]), true
}
