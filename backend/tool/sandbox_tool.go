package tool

import (
	"context"
	"fmt"
	"log"

	sandboxpkg "agent/sandbox"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

// SandboxInput defines the input for the sandbox bash tool.
type SandboxInput struct {
	Command string `json:"command" jsonschema_description:"要执行的 bash 脚本内容。可以是单条命令或多行脚本。"`
}

// GetSandboxTool creates a tool that executes bash scripts in a sandbox.
// The sandbox is per-session: each session gets its own isolated sandbox environment.
func GetSandboxTool(mgr *sandboxpkg.Manager) tool.InvokableTool {
	run := func(ctx context.Context, input *SandboxInput) (string, error) {
		sessionID := sandboxpkg.SessionIDFromContext(ctx)
		if sessionID == "" {
			return "", fmt.Errorf("sandbox: session ID not found in context")
		}
		return mgr.RunCommand(ctx, sessionID, input.Command)
	}

	t, err := utils.InferTool(
		"sandbox_bash",
		"在隔离的沙箱环境中执行 bash 脚本。每个会话拥有独立的沙箱环境，环境在首次使用时创建。"+
			"适合运行构建、测试、数据处理等需要安全隔离的命令。"+
			"注意：沙箱创建可能需要几秒钟（首次调用时），后续调用会复用已有沙箱。",
		run,
	)
	if err != nil {
		log.Fatal(err)
	}
	return t
}
