package tools

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var ErrPathEscape = errors.New("path escapes workspace boundary")

// SafeResolve resolves userPath inside workspaceRoot, blocking path traversal
// ("..") and symlink escapes outside workspaceRoot.
func SafeResolve(workspaceRoot, userPath string) (string, error) {
	if strings.TrimSpace(workspaceRoot) == "" {
		return "", fmt.Errorf("workspace root is empty")
	}

	absRoot, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return "", fmt.Errorf("resolve workspace root: %w", err)
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			realRoot = absRoot
		} else {
			return "", fmt.Errorf("eval workspace root symlinks: %w", err)
		}
	}

	cleaned := strings.TrimSpace(userPath)
	if cleaned == "" || cleaned == "." {
		return realRoot, nil
	}
	if filepath.IsAbs(cleaned) {
		return "", fmt.Errorf("%w: absolute paths are not allowed", ErrPathEscape)
	}

	joined := filepath.Clean(filepath.Join(realRoot, cleaned))
	if !isWithin(realRoot, joined) {
		return "", fmt.Errorf("%w: %s", ErrPathEscape, userPath)
	}

	// If target exists, verify its real symlink target stays inside realRoot.
	if _, err := os.Lstat(joined); err == nil {
		realTarget, err := filepath.EvalSymlinks(joined)
		if err != nil {
			return "", fmt.Errorf("eval target symlinks: %w", err)
		}
		if !isWithin(realRoot, realTarget) {
			return "", fmt.Errorf("%w: symlink points outside workspace", ErrPathEscape)
		}
		return realTarget, nil
	}

	// For new files/directories, check the deepest existing parent directory.
	parent := filepath.Dir(joined)
	for {
		if _, err := os.Lstat(parent); err == nil {
			realParent, err := filepath.EvalSymlinks(parent)
			if err != nil {
				return "", fmt.Errorf("eval parent symlinks: %w", err)
			}
			if !isWithin(realRoot, realParent) {
				return "", fmt.Errorf("%w: parent symlink points outside workspace", ErrPathEscape)
			}
			break
		}
		next := filepath.Dir(parent)
		if next == parent {
			break
		}
		parent = next
	}

	return joined, nil
}

func isWithin(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}
