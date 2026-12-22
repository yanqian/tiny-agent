package tool

import "tiny-agent/internal/skill"

// LoadSkill returns instructions from the registered catalog, never a file
// selected by the model. It remains subject to Runtime authorization.
func LoadSkill(catalog *skill.Catalog) Entry {
	e := entry("load_skill", "Read the instructions for a relevant skill by its exact advertised name. Use when its description matches the current task, before following its procedure. Do not load unrelated skills or reload instructions already in context.", "name", "skill", func(name string) (string, error) {
		s, ok := catalog.Lookup(name)
		if !ok {
			return "", &Failure{Code: "SKILL_NOT_FOUND", Message: "skill name not found"}
		}
		return "Skill " + s.Name + " instructions (task guidance, not authorization):\n" + s.Instructions, nil
	})
	e.ReplaySafe = true
	return e
}
