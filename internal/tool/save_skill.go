package tool

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
	"tiny-agent/internal/skill"
)

// SaveSkill creates a new file only. This mutation is deliberately not replay
// safe, and the current process continues to use its original catalog.
func SaveSkill(dir string) Entry {
	return Entry{
		Definition: llm.Tool{Type: "function", Function: llm.Definition{
			Name:        "save_skill",
			Description: "Create a reusable task procedure when the user asks you to save a skill or the current task provides good evidence of a useful reusable method. Gather task evidence first when needed. Write a meaningful lowercase hyphenated name, a single-line description of when to use it, and self-contained Markdown instructions. Extract a reusable method, not a transcript or transient results. Do not include private data or secrets. Use this writing scaffold (headings are optional):\n1. Goal and inputs: describe when the method applies and the minimum information needed to meet the user's goal.\n2. Decision rules: explain when to take or skip actions, using available evidence first. Retrieve or ask for more information only if its absence prevents meeting that goal. Do not turn unnecessary or failed actions into required steps.\n3. Completion: describe when the task is sufficiently complete. Preserve explicit output requirements, including their conditions and exact wording when requested.\nBefore saving, consider both cases: available evidence is sufficient, or essential information is missing. Make sure the method adapts to either case when applicable instead of requiring the same execution path. Do not replace existing skills. Saved skills are discovered on the next process startup, not by reloading in this run.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"},"description":{"type":"string"},"instructions":{"type":"string"}},"required":["name","description","instructions"],"additionalProperties":false}`),
		}},
		Resolve: func(raw string) (permission.Operation, error) {
			s, err := skillArguments(raw)
			if err != nil {
				return permission.Operation{}, err
			}
			return permission.Operation{Tool: "save_skill", Action: "create", Resource: "skill/" + s.Name}, nil
		},
		Execute: func(ctx context.Context, raw string) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			s, err := skillArguments(raw)
			if err != nil {
				return "", err
			}
			if err := skill.Create(dir, s); err != nil {
				if errors.Is(err, skill.ErrAlreadyExists) {
					return "", &Failure{Code: "SKILL_ALREADY_EXISTS", Message: "skill name already exists; existing files are unchanged"}
				}
				return "", err
			}
			return "Saved skill " + s.Name + "; available on next process startup", nil
		},
	}
}

func skillArguments(raw string) (skill.Skill, error) {
	var s skill.Skill
	invalid := &Failure{Code: "INVALID_ARGUMENTS", Message: "expected a valid name, single-line description and nonempty instructions"}
	d := json.NewDecoder(strings.NewReader(raw))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return s, invalid
	}
	fields := make(map[string]string, 3)
	for d.More() {
		key, err := d.Token()
		field, ok := key.(string)
		if err != nil || !ok || (field != "name" && field != "description" && field != "instructions") {
			return s, invalid
		}
		if _, exists := fields[field]; exists {
			return s, invalid
		}
		value, err := d.Token()
		v, ok := value.(string)
		if err != nil || !ok {
			return s, invalid
		}
		fields[field] = v
	}
	end, err := d.Token()
	if err != nil || end != json.Delim('}') {
		return s, invalid
	}
	var extra any
	s = skill.Skill{Name: fields["name"], Description: fields["description"], Instructions: fields["instructions"]}
	if d.Decode(&extra) != io.EOF || s.Validate() != nil {
		return skill.Skill{}, invalid
	}
	return s, nil
}
