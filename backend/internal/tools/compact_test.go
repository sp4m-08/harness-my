package tools

import "testing"

func TestCompactOutputStripsANSIAndDuplicates(t *testing.T) {
	raw := "\x1b[32mPASS\x1b[0m\n\x1b[32mPASS\x1b[0m\n\x1b[32mPASS\x1b[0m\nloading 10%\rloading 100%\n\n\n"
	compacted, saved := CompactOutput(raw)
	if saved <= 0 {
		t.Fatalf("expected positive saved chars, got %d", saved)
	}
	if compacted != "PASS\n  ... (repeated)\nloading 100%" {
		t.Fatalf("unexpected compacted output: %q", compacted)
	}
}

func TestWrapWithRTK(t *testing.T) {
	got := WrapWithRTK("git status")
	if got == "git status" || got == "" {
		t.Fatalf("expected rtk wrapper for simple git command, got %q", got)
	}
	chained := "git status && echo ok"
	if WrapWithRTK(chained) != chained {
		t.Fatalf("chained commands must not be wrapped")
	}
}
