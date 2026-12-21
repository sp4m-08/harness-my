package sandbox

import (
	"strings"
	"testing"
)

func TestBuildRunArgsSecurityFlags(t *testing.T) {
	args := BuildRunArgs("harness-sbx-123", "/tmp/ws", "harness-sandbox:latest")
	joined := strings.Join(args, " ")

	required := []string{
		"--network=none",
		"--user 1000:1000",
		"--cap-drop=ALL",
		"--security-opt no-new-privileges",
		"--cpus=1.0",
		"--memory=512m",
		"--pids-limit=64",
		"--read-only",
	}
	for _, flag := range required {
		if !strings.Contains(joined, flag) {
			t.Fatalf("missing required sandbox security flag %q in %q", flag, joined)
		}
	}
	if strings.Contains(joined, "docker.sock") {
		t.Fatalf("docker.sock must never be mounted inside sandbox")
	}
}
