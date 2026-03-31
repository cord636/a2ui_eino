package skill

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type LoadedSkill struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	Instructions string `json:"instructions"`
}

type SkillMeta struct {
	Name        string
	Description string
}

func LoadSkillsByName(names []string) ([]LoadedSkill, error) {
	skillsDir, ok := ResolveSkillsDir()
	if !ok {
		return nil, fmt.Errorf("skills directory is not available")
	}

	seen := map[string]bool{}
	loaded := make([]LoadedSkill, 0, len(names))
	for _, rawName := range names {
		name := normalizeSkillName(rawName)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true

		skillPath := filepath.Join(skillsDir, name, "SKILL.md")
		data, err := os.ReadFile(skillPath)
		if err != nil {
			return nil, fmt.Errorf("failed to load skill %q: %w", name, err)
		}

		description := extractDescription(string(data))
		loaded = append(loaded, LoadedSkill{
			Name:         name,
			Description:  description,
			Instructions: string(data),
		})
	}

	if len(loaded) == 0 {
		return nil, fmt.Errorf("no skills were loaded")
	}
	return loaded, nil
}

func ListSkillMetadata() ([]SkillMeta, error) {
	skillsDir, ok := ResolveSkillsDir()
	if !ok {
		return nil, nil
	}

	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return nil, err
	}

	metas := make([]SkillMeta, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		skillPath := filepath.Join(skillsDir, entry.Name(), "SKILL.md")
		data, err := os.ReadFile(skillPath)
		if err != nil {
			continue
		}

		metas = append(metas, SkillMeta{
			Name:        normalizeSkillName(entry.Name()),
			Description: extractDescription(string(data)),
		})
	}
	return metas, nil
}

func EncodeLoadedSkills(skills []LoadedSkill) (string, error) {
	payload := struct {
		LoadedSkills []LoadedSkill `json:"loadedSkills"`
	}{
		LoadedSkills: skills,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func ExtractLoadedSkillNames(raw string) []string {
	var payload struct {
		LoadedSkills []LoadedSkill `json:"loadedSkills"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return nil
	}

	names := make([]string, 0, len(payload.LoadedSkills))
	for _, item := range payload.LoadedSkills {
		if item.Name == "" {
			continue
		}
		names = append(names, item.Name)
	}
	return names
}

func normalizeSkillName(value string) string {
	return strings.TrimSpace(strings.ToLower(value))
}

func extractDescription(skillDoc string) string {
	lines := strings.Split(skillDoc, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "description:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "description:"))
		}
	}
	return ""
}
