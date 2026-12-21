package tools

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSafeResolveBlocksTraversal(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()

	if err := os.WriteFile(filepath.Join(ws, "hello.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := SafeResolve(ws, "hello.txt")
	if err != nil {
		t.Fatalf("expected valid path to resolve, got %v", err)
	}
	if filepath.Base(got) != "hello.txt" {
		t.Fatalf("unexpected resolved path: %s", got)
	}

	badPaths := []string{
		"../secret.txt",
		"sub/../../secret.txt",
		outside,
		filepath.Join(ws, "..", "escape"),
	}
	for _, bad := range badPaths {
		if _, err := SafeResolve(ws, bad); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("expected ErrPathEscape for %q, got %v", bad, err)
		}
	}
}

func TestSafeResolveBlocksSymlinkEscape(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()
	secretFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("top-secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	linkFile := filepath.Join(ws, "link.txt")
	if err := os.Symlink(secretFile, linkFile); err != nil {
		t.Skipf("symlink creation unavailable in this environment: %v", err)
	}

	if _, err := SafeResolve(ws, "link.txt"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape for file symlink, got %v", err)
	}

	linkDir := filepath.Join(ws, "dirlink")
	if err := os.Symlink(outside, linkDir); err != nil {
		t.Skipf("dir symlink creation unavailable: %v", err)
	}
	if _, err := SafeResolve(ws, "dirlink/new.txt"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape for parent dir symlink, got %v", err)
	}
}
