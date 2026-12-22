package tools

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"harness_custom/internal/skills"
	"strings"
	"time"
)

// NewDefaultRegistry returns all built-in coding tools with auto-discovered skills.
func NewDefaultRegistry() *Registry {
	return NewDefaultRegistryWithSkills(skills.Discover())
}

// NewDefaultRegistryWithSkills returns all built-in coding tools wired to a skill catalog.
func NewDefaultRegistryWithSkills(cat *skills.Catalog) *Registry {
	return NewRegistry(
		listFilesTool{},
		readFileTool{},
		searchTool{},
		writeFileTool{},
		editFileTool{},
		runCommandTool{},
		updateTasksTool{},
		loadSkillTool{catalog: cat},
	)
}

func skipDir(name string) bool {
	return name == ".git" || name == "node_modules" || name == "dist" || name == ".next" || name == ".harness_logs"
}

// 1. list_files
type listFilesTool struct{}

func (listFilesTool) Name() string        { return "list_files" }
func (listFilesTool) Permission() PermissionLevel { return PermRead }
func (listFilesTool) Description() string {
	return "List files and directories inside the workspace."
}
func (listFilesTool) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path":      map[string]any{"type": "string", "description": "Relative directory path (default '.')"},
			"max_depth": map[string]any{"type": "integer", "description": "Max directory depth (default 3)"},
		},
	}
}

func (listFilesTool) Execute(_ context.Context, execCtx ExecutionContext, raw json.RawMessage) (Result, error) {
	var args struct {
		Path     string `json:"path"`
		MaxDepth int    `json:"max_depth"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return Result{}, fmt.Errorf("invalid arguments: %w", err)
		}
	}
	if args.MaxDepth <= 0 {
		args.MaxDepth = 3
	}

	target, err := SafeResolve(execCtx.WorkspaceRoot, args.Path)
	if err != nil {
		return Result{}, err
	}

	var entries []string
	const maxEntries = 300
	err = filepath.WalkDir(target, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == target {
			return nil
		}
		rel, _ := filepath.Rel(execCtx.WorkspaceRoot, p)
		rel = filepath.ToSlash(rel)
		subRel, _ := filepath.Rel(target, p)
		depth := strings.Count(filepath.ToSlash(subRel), "/") + 1

		if d.IsDir() {
			if skipDir(d.Name()) {
				return filepath.SkipDir
			}
			entries = append(entries, rel+"/")
			if depth >= args.MaxDepth {
				return filepath.SkipDir
			}
		} else {
			entries = append(entries, rel)
		}
		if len(entries) >= maxEntries {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}

	out := "(empty directory)"
	if len(entries) > 0 {
		out = strings.Join(entries, "\n")
	}
	if len(entries) >= maxEntries {
		out += "\n... [listing capped at 300 entries]"
	}
	out, savedChars := CompactOutput(out)
	out, truncated := TruncateAndOffload(execCtx, out, MaxToolOutputChars)
	return Result{Output: out, IsTruncated: truncated, SavedTokens: savedChars / 4}, nil
}

// 2. read_file
type readFileTool struct{}

func (readFileTool) Name() string        { return "read_file" }
func (readFileTool) Permission() PermissionLevel { return PermRead }
func (readFileTool) Description() string {
	return "Read the contents of a file inside the workspace, optionally by line range."
}
func (readFileTool) Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"path"},
		"properties": map[string]any{
			"path":       map[string]any{"type": "string", "description": "Relative path to the file"},
			"start_line": map[string]any{"type": "integer", "description": "1-based start line"},
			"end_line":   map[string]any{"type": "integer", "description": "1-based inclusive end line"},
		},
	}
}

func (readFileTool) Execute(_ context.Context, execCtx ExecutionContext, raw json.RawMessage) (Result, error) {
	var args struct {
		Path      string `json:"path"`
		StartLine int    `json:"start_line"`
		EndLine   int    `json:"end_line"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return Result{}, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(args.Path) == "" {
		return Result{}, fmt.Errorf("path is required")
	}
	target, err := SafeResolve(execCtx.WorkspaceRoot, args.Path)
	if err != nil {
		return Result{}, err
	}

	data, err := os.ReadFile(target)
	if err != nil {
		return Result{}, err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return Result{}, fmt.Errorf("refusing to read binary file: %s", args.Path)
	}

	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	start := 1
	if args.StartLine > 0 {
		start = args.StartLine
	}
	end := len(lines)
	if args.EndLine > 0 && args.EndLine < end {
		end = args.EndLine
	}
	if start > len(lines) {
		return Result{Output: ""}, nil
	}

	var b strings.Builder
	for i := start; i <= end; i++ {
		fmt.Fprintf(&b, "%4d | %s\n", i, lines[i-1])
	}
	out, truncated := TruncateAndOffload(execCtx, b.String(), MaxToolOutputChars)
	return Result{Output: out, IsTruncated: truncated}, nil
}

// 3. search
type searchTool struct{}

func (searchTool) Name() string        { return "search" }
func (searchTool) Permission() PermissionLevel { return PermRead }
func (searchTool) Description() string {
	return "Search text or regex across files in the workspace."
}
func (searchTool) Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"query"},
		"properties": map[string]any{
			"query": map[string]any{"type": "string", "description": "Substring or regex to search for"},
			"path":  map[string]any{"type": "string", "description": "Optional relative file or directory"},
			"regex": map[string]any{"type": "boolean", "description": "Treat query as Go regex"},
		},
	}
}

func (searchTool) Execute(_ context.Context, execCtx ExecutionContext, raw json.RawMessage) (Result, error) {
	var args struct {
		Query string `json:"query"`
		Path  string `json:"path"`
		Regex bool   `json:"regex"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return Result{}, fmt.Errorf("invalid arguments: %w", err)
	}
	if args.Query == "" {
		return Result{}, fmt.Errorf("query is required")
	}

	var re *regexp.Regexp
	if args.Regex {
		var err error
		re, err = regexp.Compile(args.Query)
		if err != nil {
			return Result{}, fmt.Errorf("invalid regex: %w", err)
		}
	}

	root, err := SafeResolve(execCtx.WorkspaceRoot, args.Path)
	if err != nil {
		return Result{}, err
	}

	var matches []string
	const maxMatches = 100
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if p != root && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > 1024*1024 {
			return nil
		}
		rawFile, err := os.ReadFile(p)
		if err != nil || bytes.IndexByte(rawFile, 0) >= 0 {
			return nil
		}

		rel, _ := filepath.Rel(execCtx.WorkspaceRoot, p)
		rel = filepath.ToSlash(rel)
		scanner := bufio.NewScanner(bytes.NewReader(rawFile))
		lineNo := 0
		for scanner.Scan() {
			lineNo++
			line := scanner.Text()
			hit := false
			if re != nil {
				hit = re.MatchString(line)
			} else {
				hit = strings.Contains(line, args.Query)
			}
			if hit {
				matches = append(matches, fmt.Sprintf("%s:%d: %s", rel, lineNo, strings.TrimSpace(line)))
				if len(matches) >= maxMatches {
					return fs.SkipAll
				}
			}
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}

	out := "No matches found."
	if len(matches) > 0 {
		out = strings.Join(matches, "\n")
	}
	out, savedChars := CompactOutput(out)
	out, truncated := TruncateAndOffload(execCtx, out, MaxToolOutputChars)
	return Result{Output: out, IsTruncated: truncated, SavedTokens: savedChars / 4}, nil
}

// 4. write_file
type writeFileTool struct{}

func (writeFileTool) Name() string        { return "write_file" }
func (writeFileTool) Permission() PermissionLevel { return PermWrite }
func (writeFileTool) Description() string {
	return "Create or overwrite a file in the workspace."
}
func (writeFileTool) Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"path", "content"},
		"properties": map[string]any{
			"path":    map[string]any{"type": "string", "description": "Relative path to write"},
			"content": map[string]any{"type": "string", "description": "Full file contents"},
		},
	}
}

func (writeFileTool) Execute(ctx context.Context, execCtx ExecutionContext, raw json.RawMessage) (Result, error) {
	var args struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return Result{}, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(args.Path) == "" {
		return Result{}, fmt.Errorf("path is required")
	}
	target, err := SafeResolve(execCtx.WorkspaceRoot, args.Path)
	if err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return Result{}, err
	}
	if err := os.WriteFile(target, []byte(args.Content), 0o644); err != nil {
		return Result{}, err
	}
	rel, _ := filepath.Rel(execCtx.WorkspaceRoot, target)
	rel = filepath.ToSlash(rel)
	out := fmt.Sprintf("Wrote %d bytes to %s", len(args.Content), rel)
	if check := checkSyntaxInSandbox(ctx, execCtx, rel); check != "" {
		out += "\n" + check
	}
	return Result{
		Output:       out,
		ChangedPaths: []string{rel},
	}, nil
}

// 5. edit_file
type editFileTool struct{}

func (editFileTool) Name() string        { return "edit_file" }
func (editFileTool) Permission() PermissionLevel { return PermWrite }
func (editFileTool) Description() string {
	return "Replace exact text inside an existing workspace file."
}
func (editFileTool) Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"path", "old_text", "new_text"},
		"properties": map[string]any{
			"path":        map[string]any{"type": "string"},
			"old_text":    map[string]any{"type": "string"},
			"new_text":    map[string]any{"type": "string"},
			"replace_all": map[string]any{"type": "boolean"},
		},
	}
}

func (editFileTool) Execute(ctx context.Context, execCtx ExecutionContext, raw json.RawMessage) (Result, error) {
	var args struct {
		Path       string `json:"path"`
		OldText    string `json:"old_text"`
		NewText    string `json:"new_text"`
		ReplaceAll bool   `json:"replace_all"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return Result{}, fmt.Errorf("invalid arguments: %w", err)
	}
	if args.OldText == "" {
		return Result{}, fmt.Errorf("old_text must not be empty")
	}
	target, err := SafeResolve(execCtx.WorkspaceRoot, args.Path)
	if err != nil {
		return Result{}, err
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return Result{}, err
	}
	content := string(data)
	count := strings.Count(content, args.OldText)
	if count == 0 {
		return Result{}, fmt.Errorf("old_text not found in %s", args.Path)
	}
	if count > 1 && !args.ReplaceAll {
		return Result{}, fmt.Errorf("old_text matched %d times; provide more context or set replace_all=true", count)
	}
	updated := strings.ReplaceAll(content, args.OldText, args.NewText)
	if err := os.WriteFile(target, []byte(updated), 0o644); err != nil {
		return Result{}, err
	}
	rel, _ := filepath.Rel(execCtx.WorkspaceRoot, target)
	rel = filepath.ToSlash(rel)
	out := fmt.Sprintf("Updated %s (%d replacement(s))", rel, count)
	if check := checkSyntaxInSandbox(ctx, execCtx, rel); check != "" {
		out += "\n" + check
	}
	return Result{
		Output:       out,
		ChangedPaths: []string{rel},
	}, nil
}

// 6. run_command
type runCommandTool struct{}

func (runCommandTool) Name() string        { return "run_command" }
func (runCommandTool) Permission() PermissionLevel { return PermExecute }
func (runCommandTool) Description() string {
	return "Run a shell command inside the session's isolated Docker sandbox."
}
func (runCommandTool) Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"command"},
		"properties": map[string]any{
			"command":         map[string]any{"type": "string", "description": "Shell command to execute in /workspace"},
			"timeout_seconds": map[string]any{"type": "integer", "description": "Timeout in seconds (max 30)"},
		},
	}
}

func (runCommandTool) Execute(ctx context.Context, execCtx ExecutionContext, raw json.RawMessage) (Result, error) {
	var args struct {
		Command        string `json:"command"`
		TimeoutSeconds int    `json:"timeout_seconds"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return Result{}, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(args.Command) == "" {
		return Result{}, fmt.Errorf("command is required")
	}
	if execCtx.Sandbox == nil {
		return Result{}, fmt.Errorf("sandbox is not configured")
	}
	if _, err := execCtx.Sandbox.EnsureStarted(ctx, execCtx.SessionID, execCtx.WorkspaceRoot); err != nil {
		return Result{}, err
	}
	timeout := time.Duration(args.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	cmdToRun := WrapWithRTK(args.Command)
	res, err := execCtx.Sandbox.Exec(ctx, execCtx.SessionID, cmdToRun, timeout)
	if err != nil {
		return Result{}, err
	}
	compactedOut, savedChars := CompactOutput(res.Output)
	formatted := fmt.Sprintf("exit_code=%d duration_ms=%d\n%s", res.ExitCode, res.DurationMs, compactedOut)
	out, truncated := TruncateAndOffload(execCtx, formatted, MaxToolOutputChars)
	return Result{Output: out, IsTruncated: truncated, SavedTokens: savedChars / 4}, nil
}

func checkSyntaxInSandbox(ctx context.Context, execCtx ExecutionContext, relPath string) string {
	if execCtx.Sandbox == nil {
		return ""
	}
	var checkCmd string
	switch strings.ToLower(filepath.Ext(relPath)) {
	case ".py":
		checkCmd = fmt.Sprintf("python3 -m py_compile %q", relPath)
	case ".js", ".mjs":
		checkCmd = fmt.Sprintf("node --check %q", relPath)
	case ".go":
		checkCmd = fmt.Sprintf("gofmt -e %q >/dev/null", relPath)
	default:
		return ""
	}
	if _, err := execCtx.Sandbox.EnsureStarted(ctx, execCtx.SessionID, execCtx.WorkspaceRoot); err != nil {
		return ""
	}
	res, err := execCtx.Sandbox.Exec(ctx, execCtx.SessionID, checkCmd, 5*time.Second)
	if err != nil {
		return ""
	}
	if res.ExitCode != 0 {
		return "[SYNTAX CHECK FAILED]\n" + strings.TrimSpace(res.Output)
	}
	return "[syntax ok]"
}

// 7. update_tasks
type updateTasksTool struct{}

func (updateTasksTool) Name() string               { return "update_tasks" }
func (updateTasksTool) Permission() PermissionLevel { return PermWrite }
func (updateTasksTool) Description() string {
	return "Create or update structured feature/task progress in tasks.json (status: pending, in_progress, passing, or failed)."
}
func (updateTasksTool) Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"tasks"},
		"properties": map[string]any{
			"tasks": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"id", "title", "status"},
					"properties": map[string]any{
						"id":     map[string]any{"type": "string"},
						"title":  map[string]any{"type": "string"},
						"status": map[string]any{"type": "string", "enum": []string{"pending", "in_progress", "passing", "failed"}},
					},
				},
			},
		},
	}
}

func (updateTasksTool) Execute(_ context.Context, execCtx ExecutionContext, raw json.RawMessage) (Result, error) {
	type taskItem struct {
		ID     string `json:"id"`
		Title  string `json:"title"`
		Status string `json:"status"`
	}
	var args struct {
		Tasks []taskItem `json:"tasks"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return Result{}, fmt.Errorf("invalid arguments: %w", err)
	}
	counts := map[string]int{}
	for _, item := range args.Tasks {
		switch item.Status {
		case "pending", "in_progress", "passing", "failed":
			counts[item.Status]++
		default:
			return Result{}, fmt.Errorf("invalid status %q for task %q", item.Status, item.ID)
		}
	}
	target, err := SafeResolve(execCtx.WorkspaceRoot, "tasks.json")
	if err != nil {
		return Result{}, err
	}
	pretty, err := json.MarshalIndent(args.Tasks, "", "  ")
	if err != nil {
		return Result{}, err
	}
	if err := os.WriteFile(target, append(pretty, '\n'), 0o644); err != nil {
		return Result{}, err
	}
	return Result{
		Output: fmt.Sprintf("Updated tasks.json (%d tasks: %d passing, %d in_progress, %d pending, %d failed)",
			len(args.Tasks), counts["passing"], counts["in_progress"], counts["pending"], counts["failed"]),
		ChangedPaths: []string{"tasks.json"},
	}, nil
}

// 8. load_skill
type loadSkillTool struct {
	catalog *skills.Catalog
}

func (loadSkillTool) Name() string               { return "load_skill" }
func (loadSkillTool) Permission() PermissionLevel { return PermRead }
func (loadSkillTool) Description() string {
	return "Load full instructions or a reference file for an installed harness skill (progressive disclosure). Always load relevant design skills before creating or editing UI, frontend, or animated code."
}
func (loadSkillTool) Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"name"},
		"properties": map[string]any{
			"name": map[string]any{"type": "string", "description": "Skill name from the available skills list (e.g. frontend-design, impeccable, motion-design, design-taste-frontend, web-design-guidelines, ui-ux-pro-max, shadcn)"},
			"file": map[string]any{"type": "string", "description": "Optional relative reference file inside the skill directory"},
		},
	}
}

func (t loadSkillTool) Execute(_ context.Context, _ ExecutionContext, raw json.RawMessage) (Result, error) {
	var args struct {
		Name string `json:"name"`
		File string `json:"file"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return Result{}, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(args.Name) == "" {
		return Result{}, fmt.Errorf("name is required")
	}
	cat := t.catalog
	if cat == nil {
		cat = skills.Discover()
	}
	content, err := cat.Load(args.Name, args.File)
	if err != nil {
		return Result{}, err
	}
	out, truncated := TruncateOutput(content, 20000)
	return Result{Output: out, IsTruncated: truncated}, nil
}
