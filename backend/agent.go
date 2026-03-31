package main

import (
	"agent/model"
	sandboxpkg "agent/sandbox"
	agenttool "agent/tool"
	"context"
	"strings"

	localbk "github.com/cloudwego/eino-ext/adk/backend/local"
	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/adk/prebuilt/deep"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
)

func buildAgent(ctx context.Context, sandboxMgr *sandboxpkg.Manager) (adk.Agent, error) {
	cm := model.NewGPTModel()

	backend, err := localbk.NewBackend(ctx, &localbk.Config{})
	if err != nil {
		return nil, err
	}

	loadSkillsTool := agenttool.GetLoadSkillsTool()
	followupTool := agenttool.GetFollowUpTool()

	tools := []tool.BaseTool{loadSkillsTool, followupTool}
	if sandboxMgr != nil {
		tools = append(tools, agenttool.GetSandboxTool(sandboxMgr))
	}

	return deep.New(ctx, &deep.Config{
		Name:           "Agent",
		Description:    "An agent that can load skills, ask follow-up questions, and execute bash scripts in sandboxes.",
		ChatModel:      cm,
		Backend:        backend,
		StreamingShell: backend,
		MaxIteration:   50,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: tools,
			},
		},
		ModelRetryConfig: &adk.ModelRetryConfig{
			MaxRetries: 5,
			IsRetryAble: func(_ context.Context, err error) bool {
				return strings.Contains(err.Error(), "429") ||
					strings.Contains(err.Error(), "Too Many Requests") ||
					strings.Contains(err.Error(), "qpm limit")
			},
		},
	})
}
