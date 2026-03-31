package skill

import (
	"os"
	"path/filepath"
	"strings"
)

func ResolveSkillsDir() (string, bool) {
	skillsDir := strings.TrimSpace(os.Getenv("EINO_EXT_SKILLS_DIR"))

	candidates := []string{}
	if skillsDir != "" {
		candidates = append(candidates, skillsDir)
	}

	candidates = append(candidates,
		"./skill/skills",
	)

	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		absSkillsDir, absErr := filepath.Abs(candidate)
		if absErr != nil {
			continue
		}
		fi, err := os.Stat(absSkillsDir)
		if err != nil || !fi.IsDir() {
			continue
		}
		return absSkillsDir, true
	}

	return "", false
}
