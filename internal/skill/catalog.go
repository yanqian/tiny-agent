package skill

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Skill is a reusable procedure, not a new executable tool.
type Skill struct {
	Name         string
	Description  string
	Instructions string
}

// Metadata is the only part advertised before a skill is requested.
type Metadata struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Catalog is a read-only snapshot of the caller-selected skill directory.
// Only metadata enters the initial model request.
type Catalog struct {
	metadata []Metadata
	skills   map[string]Skill
}

var validName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Load reads SKILL.md from each immediate, non-hidden subdirectory. It
// intentionally supports just single-line name and description frontmatter,
// not the full Agent Skills format or YAML syntax.
func Load(dir string) (*Catalog, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	catalog := &Catalog{skills: make(map[string]Skill)}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path := filepath.Join(dir, entry.Name(), "SKILL.md")
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("skill file must be regular: %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		s, err := parse(string(data))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if s.Name != entry.Name() {
			return nil, fmt.Errorf("%s: skill name must match its directory", path)
		}
		catalog.skills[s.Name] = s
		catalog.metadata = append(catalog.metadata, Metadata{Name: s.Name, Description: s.Description})
	}
	return catalog, nil
}

// Metadata returns a detached list in directory-name order.
func (c *Catalog) Metadata() []Metadata {
	return append([]Metadata{}, c.metadata...)
}

// Lookup uses only a registered name. Model arguments are never file paths.
func (c *Catalog) Lookup(name string) (Skill, bool) {
	s, ok := c.skills[name]
	return s, ok
}

func parse(raw string) (Skill, error) {
	var s Skill
	if !utf8.ValidString(raw) {
		return s, fmt.Errorf("skill must be UTF-8")
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	if len(lines) == 0 || lines[0] != "---" {
		return s, fmt.Errorf("expected opening frontmatter delimiter")
	}
	fields := make(map[string]string, 2)
	for i, line := range lines[1:] {
		if line == "---" {
			s = Skill{
				Name:         fields["name"],
				Description:  fields["description"],
				Instructions: strings.TrimSpace(strings.Join(lines[i+2:], "\n")),
			}
			if !validName.MatchString(s.Name) || len(s.Name) > 64 ||
				s.Description == "" || s.Instructions == "" {
				return Skill{}, fmt.Errorf("expected valid name, description and instructions")
			}
			return s, nil
		}
		key, value, ok := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		if !ok || (key != "name" && key != "description") || value == "" {
			return Skill{}, fmt.Errorf("expected single-line name or description")
		}
		if _, exists := fields[key]; exists {
			return Skill{}, fmt.Errorf("duplicate frontmatter field %q", key)
		}
		fields[key] = value
	}
	return s, fmt.Errorf("missing closing frontmatter delimiter")
}
