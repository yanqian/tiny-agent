package skill

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

var ErrAlreadyExists = errors.New("skill already exists")

// Validate enforces the same restricted format used by discovery. In
// particular a name is never a path and a description cannot add frontmatter.
func (s Skill) Validate() error {
	if !validName.MatchString(s.Name) || len(s.Name) > 64 ||
		strings.TrimSpace(s.Description) == "" || strings.ContainsAny(s.Description, "\r\n") ||
		strings.TrimSpace(s.Instructions) == "" ||
		!utf8.ValidString(s.Description) || !utf8.ValidString(s.Instructions) ||
		strings.ContainsRune(s.Description, 0) || strings.ContainsRune(s.Instructions, 0) {
		return fmt.Errorf("expected valid name, single-line description and nonempty UTF-8 instructions")
	}
	return nil
}

// Create writes a new skill under the caller-selected directory, without
// modifying the current Catalog snapshot. Existing paths are never replaced.
func Create(dir string, s Skill) error {
	if err := s.Validate(); err != nil {
		return err
	}
	target := filepath.Join(dir, s.Name)
	if err := os.Mkdir(target, 0700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return ErrAlreadyExists
		}
		return err
	}
	path := filepath.Join(target, "SKILL.md")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.Join(err, os.Remove(target))
	}
	body := "---\nname: " + s.Name + "\ndescription: " + strings.TrimSpace(s.Description) +
		"\n---\n" + strings.TrimSpace(strings.ReplaceAll(s.Instructions, "\r\n", "\n")) + "\n"
	_, writeErr := file.WriteString(body)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		// Clean up our own incomplete creation on ordinary failure. Process
		// crashes and concurrent catalog discovery are outside this scope.
		return errors.Join(err, os.Remove(path), os.Remove(target))
	}
	return nil
}
