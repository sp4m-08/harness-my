package tools

import (
	"regexp"
	"strings"
)

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// CompactOutput implements Rust Token Killer (RTK)-style output filtering in Go:
// strips ANSI escape codes, collapses carriage-return progress spam, and
// deduplicates consecutive identical lines. Returns the compacted text and chars saved.
func CompactOutput(raw string) (string, int) {
	if raw == "" {
		return "", 0
	}
	origLen := len(raw)

	clean := ansiRE.ReplaceAllString(raw, "")
	clean = strings.ReplaceAll(clean, "\r\n", "\n")

	lines := strings.Split(clean, "\n")
	out := make([]string, 0, len(lines))
	prev := ""
	repeatCount := 0

	flushRepeats := func() {
		if repeatCount > 1 {
			out = append(out, "  ... (repeated)")
		}
		repeatCount = 0
	}

	for _, line := range lines {
		// Keep only the final overwrite on lines containing carriage returns (progress bars).
		if idx := strings.LastIndexByte(line, '\r'); idx >= 0 {
			line = line[idx+1:]
		}
		trimmedRight := strings.TrimRight(line, " \t")
		if trimmedRight == "" {
			if len(out) > 0 && out[len(out)-1] != "" {
				flushRepeats()
				out = append(out, "")
				prev = ""
			}
			continue
		}
		if trimmedRight == prev {
			repeatCount++
			continue
		}
		flushRepeats()
		out = append(out, trimmedRight)
		prev = trimmedRight
	}
	flushRepeats()

	compacted := strings.TrimSpace(strings.Join(out, "\n"))
	saved := origLen - len(compacted)
	if saved < 0 {
		saved = 0
	}
	return compacted, saved
}

// WrapWithRTK prefixes simple, unchained CLI commands with `rtk` inside the sandbox
// (falling back to the raw command if rtk is unavailable or rejects a flag).
func WrapWithRTK(command string) string {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" || strings.ContainsAny(trimmed, ";|&><\n`$") {
		return command
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return command
	}
	switch fields[0] {
	case "ls", "git", "rg", "grep", "find", "diff", "wc":
		return "if command -v rtk >/dev/null 2>&1; then rtk " + trimmed + " || " + trimmed + "; else " + trimmed + "; fi"
	default:
		return command
	}
}
