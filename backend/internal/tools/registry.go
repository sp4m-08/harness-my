package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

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
	CallID        string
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

// TruncateAndOffload keeps head+tail in context and writes oversized full outputs
// into .harness_logs/<call_id>.log so the model can inspect omitted lines via read_file.
func TruncateAndOffload(execCtx ExecutionContext, s string, maxChars int) (string, bool) {
	if maxChars <= 0 {
		maxChars = MaxToolOutputChars
	}
	if len(s) <= maxChars {
		return s, false
	}
	truncated, _ := TruncateOutput(s, maxChars)
	if execCtx.WorkspaceRoot == "" {
		return truncated, true
	}
	safeID := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, execCtx.CallID)
	if safeID == "" {
		safeID = "tool_output"
	}
	relLog := filepath.ToSlash(filepath.Join(".harness_logs", safeID+".log"))
	target, err := SafeResolve(execCtx.WorkspaceRoot, relLog)
	if err != nil {
		return truncated, true
	}
	if mkErr := os.MkdirAll(filepath.Dir(target), 0o755); mkErr != nil {
		return truncated, true
	}
	if wErr := os.WriteFile(target, []byte(s), 0o644); wErr != nil {
		return truncated, true
	}
	return fmt.Sprintf("%s\n\n[full output (%d chars) saved to %s — use read_file with start_line/end_line or search to inspect omitted lines]", truncated, len(s), relLog), true
}
