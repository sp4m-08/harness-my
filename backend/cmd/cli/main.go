package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"harness_custom/internal/agent"
	"harness_custom/internal/config"
	"harness_custom/internal/model"
	"harness_custom/internal/modes"
	"harness_custom/internal/sandbox"
	"harness_custom/internal/skills"
	"harness_custom/internal/tools"
)

type cliSink struct{}

func (cliSink) Emit(_ context.Context, ev agent.AgentEvent) {
	switch ev.Type {
	case "message.delta":
		fmt.Print(ev.Data["delta"])
	case "message.completed":
		fmt.Println()
	case "tool.call_started":
		fmt.Printf("\n[tool:%s] args=%s\n", ev.Data["name"], ev.Data["arguments"])
	case "tool.call_completed":
		fmt.Printf("[tool:%s -> %s]\n", ev.Data["name"], ev.Data["status"])
	case "error":
		fmt.Printf("\n[error] %v\n", ev.Data["message"])
	}
}

type cliGate struct {
	reader *bufio.Reader
}

func (g *cliGate) RequestToolApproval(_ context.Context, req agent.ToolApprovalRequest) (bool, error) {
	fmt.Printf("\nApprove %s (%s) with args %s? [y/N]: ", req.ToolName, req.Permission, string(req.Arguments))
	line, _ := g.reader.ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes", nil
}

func (g *cliGate) RequestPlanApproval(_ context.Context, _ string) (bool, error) {
	fmt.Print("\nApprove plan? [y/N]: ")
	line, _ := g.reader.ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes", nil
}

func main() {
	providerName := flag.String("provider", "openrouter", "model provider (openrouter|openai)")
	modelID := flag.String("model", "openai/gpt-4o-mini", "model id")
	modeName := flag.String("mode", "action", "mode (ask|plan|action)")
	effort := flag.String("effort", "", "reasoning effort (low|medium|high)")
	auto := flag.Bool("auto-approve", false, "skip write/execute approval prompts")
	workspace := flag.String("workspace", ".", "workspace directory")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}
	reg, err := config.LoadRegistry()
	if err != nil {
		fmt.Fprintf(os.Stderr, "registry error: %v\n", err)
		os.Exit(1)
	}
	modelSpec, ok := reg.FindModel(*providerName, *modelID)
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown model %s/%s\n", *providerName, *modelID)
		os.Exit(1)
	}
	modeSpec, ok := reg.FindMode(*modeName)
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown mode %s\n", *modeName)
		os.Exit(1)
	}

	var prov model.Provider
	var apiKey string
	switch *providerName {
	case "openrouter":
		prov = model.NewOpenRouterProvider(cfg.OpenRouterBaseURL)
		apiKey = os.Getenv("OPENROUTER_API_KEY")
	case "openai":
		prov = model.NewOpenAIProvider(cfg.OpenAIBaseURL)
		apiKey = os.Getenv("OPENAI_API_KEY")
	default:
		fmt.Fprintf(os.Stderr, "unsupported provider: %s\n", *providerName)
		os.Exit(1)
	}

	prompt := strings.Join(flag.Args(), " ")
	reader := bufio.NewReader(os.Stdin)
	if prompt == "" {
		fmt.Print("Task: ")
		prompt, _ = reader.ReadString('\n')
		prompt = strings.TrimSpace(prompt)
	}

	skillCat := skills.Discover()
	res, err := agent.NewRunner().Run(context.Background(), agent.RunConfig{
		SessionID:       "cli-session",
		WorkspaceRoot:   *workspace,
		Provider:        prov,
		APIKey:          apiKey,
		Model:           modelSpec,
		Mode:            modes.NewPolicy(modeSpec, *auto),
		ReasoningEffort: *effort,
		Tools:           tools.NewDefaultRegistryWithSkills(skillCat),
		Skills:          skillCat,
		Sandbox:         sandbox.NewDockerSandbox(cfg.SandboxImage),
		Sink:            cliSink{},
		Gate:            &cliGate{reader: reader},
	}, nil, prompt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "run error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("\n[stop=%s tokens=%d]\n", res.StopReason, res.TotalUsage.TotalTokens)
}
