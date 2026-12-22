package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogDiscoverAndLoad(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "impeccable")
	refDir := filepath.Join(skillDir, "reference")
	if err := os.MkdirAll(refDir, 0o755); err != nil {
		t.Fatal(err)
	}
	skillMD := `---
name: impeccable
description: >-
  Craft exceptional interfaces
  with deliberate hierarchy.
---

# Impeccable Body
Follow craft-floor.
`
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillMD), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(refDir, "craft-floor.md"), []byte("Check contrast and spacing."), 0o644); err != nil {
		t.Fatal(err)
	}

	cat := Discover(root)
	list := cat.List()
	if len(list) != 1 || list[0].Name != "impeccable" {
		t.Fatalf("unexpected skill list: %+v", list)
	}
	if !strings.Contains(list[0].Description, "deliberate hierarchy") {
		t.Fatalf("expected folded YAML description, got %q", list[0].Description)
	}

	mainOut, err := cat.Load("impeccable", "")
	if err != nil {
		t.Fatalf("load main skill: %v", err)
	}
	if !strings.Contains(mainOut, "Impeccable Body") || !strings.Contains(mainOut, "reference/craft-floor.md") {
		t.Fatalf("expected body and ref listing, got:\n%s", mainOut)
	}

	refOut, err := cat.Load("impeccable", "reference/craft-floor.md")
	if err != nil {
		t.Fatalf("load reference file: %v", err)
	}
	if !strings.Contains(refOut, "Check contrast and spacing.") {
		t.Fatalf("unexpected reference content: %s", refOut)
	}

	if _, err := cat.Load("impeccable", "../secret.txt"); err == nil {
		t.Fatalf("expected traversal rejection")
	}
}

func TestDiscoverRepoDesignSkills(t *testing.T) {
	cat := Discover()
	required := []string{
		"impeccable",
		"frontend-design",
		"web-design-guidelines",
		"ui-ux-pro-max",
		"shadcn",
		"design-taste-frontend",
		"motion-design",
	}
	for _, name := range required {
		if _, ok := cat.Get(name); !ok {
			t.Fatalf("expected installed repo skill %q in catalog root %q", name, cat.Root())
		}
	}
}
