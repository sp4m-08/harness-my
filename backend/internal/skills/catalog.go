package skills

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed all:bundled
var bundledFS embed.FS

// Skill describes an installed harness skill discovered from SKILL.md.
type Skill struct {
	Name        string
	Description string
	Dir         string
	Path        string
}

// Catalog holds discovered skills keyed by normalized name.
type Catalog struct {
	root   string
	fsys   fs.FS
	skills map[string]Skill
	order  []string
}

// Discover scans the first valid skills root (explicit dirs, HARNESS_SKILLS_DIR,
// .agents/skills / skills walking up from cwd, or the embedded desktop bundle).
func Discover(dirs ...string) *Catalog {
	candidates := dirs
	if len(candidates) == 0 {
		if env := strings.TrimSpace(os.Getenv("HARNESS_SKILLS_DIR")); env != "" {
			candidates = append(candidates, env)
		}
		candidates = append(candidates,
			filepath.Join(".agents", "skills"),
			filepath.Join("..", ".agents", "skills"),
			filepath.Join("..", "..", ".agents", "skills"),
			filepath.Join("..", "..", "..", ".agents", "skills"),
			"skills",
			filepath.Join("..", "skills"),
		)
	}

	for _, dir := range candidates {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		if loaded, ok := loadFromDir(dir); ok {
			return loaded
		}
	}
	if len(dirs) == 0 {
		if sub, err := fs.Sub(bundledFS, "bundled"); err == nil {
			if loaded, ok := loadFromFS("bundled://skills", sub); ok {
				return loaded
			}
		}
	}
	return &Catalog{skills: make(map[string]Skill)}
}

func loadFromDir(root string) (*Catalog, bool) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, false
	}
	return loadFromFS(absRoot, os.DirFS(absRoot))
}

func loadFromFS(rootLabel string, fsys fs.FS) (*Catalog, bool) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, false
	}

	cat := &Catalog{
		root:   rootLabel,
		fsys:   fsys,
		skills: make(map[string]Skill),
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		skillDir := entry.Name()
		skillFile := path.Join(skillDir, "SKILL.md")
		raw, rErr := fs.ReadFile(fsys, skillFile)
		if rErr != nil {
			continue
		}
		name, desc, _ := parseFrontmatter(string(raw))
		if name == "" {
			name = entry.Name()
		}
		key := normalizeName(name)
		cat.skills[key] = Skill{
			Name:        name,
			Description: desc,
			Dir:         skillDir,
			Path:        skillFile,
		}
		cat.order = append(cat.order, key)
	}
	if len(cat.order) == 0 {
		return nil, false
	}
	sort.Slice(cat.order, func(i, j int) bool {
		return cat.skills[cat.order[i]].Name < cat.skills[cat.order[j]].Name
	})
	return cat, true
}

func normalizeName(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func (c *Catalog) Root() string {
	if c == nil {
		return ""
	}
	return c.root
}

func (c *Catalog) List() []Skill {
	if c == nil || len(c.order) == 0 {
		return nil
	}
	out := make([]Skill, 0, len(c.order))
	for _, key := range c.order {
		out = append(out, c.skills[key])
	}
	return out
}

func (c *Catalog) Get(name string) (Skill, bool) {
	if c == nil {
		return Skill{}, false
	}
	s, ok := c.skills[normalizeName(name)]
	return s, ok
}

// SummaryBlock formats a compact progressive-disclosure skill list for the system prompt.
func (c *Catalog) SummaryBlock() string {
	list := c.List()
	if len(list) == 0 {
		return ""
	}
	var b strings.Builder
	for _, sk := range list {
		desc := strings.Join(strings.Fields(sk.Description), " ")
		if len(desc) > 190 {
			desc = desc[:187] + "..."
		}
		if desc == "" {
			desc = "Specialized workflow guidance."
		}
		b.WriteString(fmt.Sprintf("- `%s`: %s\n", sk.Name, desc))
	}
	return strings.TrimSpace(b.String())
}

// Load returns the SKILL.md body (plus available reference files) or reads a
// specific relative reference file inside the skill directory safely.
func (c *Catalog) Load(name, refFile string) (string, error) {
	sk, ok := c.Get(name)
	if !ok {
		names := make([]string, 0, len(c.order))
		for _, s := range c.List() {
			names = append(names, s.Name)
		}
		if len(names) == 0 {
			return "", fmt.Errorf("skill %q not found (no harness skills loaded)", name)
		}
		return "", fmt.Errorf("skill %q not found; available skills: %s", name, strings.Join(names, ", "))
	}

	refFile = strings.TrimSpace(refFile)
	if refFile != "" {
		cleanRef := path.Clean(filepath.ToSlash(refFile))
		if filepath.IsAbs(refFile) || cleanRef == "." || cleanRef == ".." || strings.HasPrefix(cleanRef, "../") || !fs.ValidPath(cleanRef) {
			return "", fmt.Errorf("invalid skill reference path %q", refFile)
		}
		joined := path.Join(sk.Dir, cleanRef)
		if !strings.HasPrefix(c.root, "bundled://") {
			if _, err := safeResolveInside(filepath.Join(c.root, sk.Dir), refFile); err != nil {
				return "", err
			}
		}
		raw, err := fs.ReadFile(c.fsys, joined)
		if err != nil {
			return "", fmt.Errorf("read skill reference %q: %w", refFile, err)
		}
		return fmt.Sprintf("# Skill `%s` (%s)\n\n%s", sk.Name, cleanRef, string(raw)), nil
	}

	raw, err := fs.ReadFile(c.fsys, sk.Path)
	if err != nil {
		return "", fmt.Errorf("read skill %q: %w", sk.Name, err)
	}
	_, _, body := parseFrontmatter(string(raw))
	refs := listSkillReferences(c.fsys, sk.Dir, 25)

	var out strings.Builder
	out.WriteString(fmt.Sprintf("# Skill: %s\n\n%s", sk.Name, strings.TrimSpace(body)))
	if len(refs) > 0 {
		out.WriteString("\n\n## Available reference files (pass `file` to `load_skill` to read)\n")
		for _, rf := range refs {
			out.WriteString("- `" + rf + "`\n")
		}
	}
	return out.String(), nil
}

func listSkillReferences(fsys fs.FS, skillDir string, limit int) []string {
	var refs []string
	allowedRoots := []string{"reference", "references", "subskills", "docs"}
	for _, sub := range allowedRoots {
		subDir := path.Join(skillDir, sub)
		if _, err := fs.Stat(fsys, subDir); err != nil {
			continue
		}
		_ = fs.WalkDir(fsys, subDir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			ext := strings.ToLower(path.Ext(d.Name()))
			if ext != ".md" && ext != ".txt" && ext != ".json" {
				return nil
			}
			rel := strings.TrimPrefix(p, skillDir+"/")
			if rel != p {
				refs = append(refs, rel)
			}
			if len(refs) >= limit {
				return fs.SkipAll
			}
			return nil
		})
		if len(refs) >= limit {
			break
		}
	}
	sort.Strings(refs)
	return refs
}

func safeResolveInside(root, rel string) (string, error) {
	if filepath.IsAbs(rel) {
		return "", fmt.Errorf("absolute skill reference paths are forbidden")
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid skill reference path %q", rel)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if realRoot, err := filepath.EvalSymlinks(absRoot); err == nil {
		absRoot = realRoot
	}
	candidate := filepath.Join(absRoot, clean)
	realCand, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", fmt.Errorf("reference %q not found", rel)
	}
	relCheck, err := filepath.Rel(absRoot, realCand)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("skill reference %q escapes skill directory", rel)
	}
	return realCand, nil
}

// parseFrontmatter extracts YAML name, description, and markdown body from SKILL.md.
func parseFrontmatter(raw string) (name, description, body string) {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return "", "", norm
	}
	endIdx := strings.Index(norm[4:], "\n---")
	if endIdx < 0 {
		return "", "", norm
	}
	fm := norm[4 : 4+endIdx]
	rest := norm[4+endIdx+4:]
	body = strings.TrimPrefix(rest, "\n")

	lines := strings.Split(fm, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		if strings.HasPrefix(line, "name:") {
			name = unquoteYAML(strings.TrimPrefix(line, "name:"))
			continue
		}
		if strings.HasPrefix(line, "description:") {
			val := strings.TrimSpace(strings.TrimPrefix(line, "description:"))
			if val == ">" || val == ">-" || val == "|" || val == "|-" {
				var parts []string
				for j := i + 1; j < len(lines); j++ {
					next := lines[j]
					if strings.TrimSpace(next) == "" {
						continue
					}
					if !strings.HasPrefix(next, " ") && !strings.HasPrefix(next, "\t") {
						break
					}
					parts = append(parts, strings.TrimSpace(next))
					i = j
				}
				description = strings.Join(parts, " ")
			} else {
				description = unquoteYAML(val)
			}
		}
	}
	return name, description, body
}

func unquoteYAML(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}
