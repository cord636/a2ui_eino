package tool

import (
	"context"
	"log"

	skillpkg "agent/skill"

	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type LoadSkillsInput struct {
	Skills []string `json:"skills"`
}

func loadSkills(_ context.Context, input *LoadSkillsInput) (string, error) {
	loaded, err := skillpkg.LoadSkillsByName(input.Skills)
	if err != nil {
		return "", err
	}
	return skillpkg.EncodeLoadedSkills(loaded)
}

func GetLoadSkillsTool() einotool.InvokableTool {
	t, err := utils.InferTool(
		"load_skills",
		"Load one or more skills by name from the configured skills directory. Use this before following any skill-specific workflow. Input must be a JSON object with a skills array.",
		loadSkills,
	)
	if err != nil {
		log.Fatal(err)
	}
	return t
}
