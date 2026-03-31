package main

import (
	"context"
	"log"
	"os"

	sandboxpkg "agent/sandbox"
	"agent/store"

	"github.com/cloudwego/eino/adk"

	"agent/mem"

	"agent/server"
)

func main() {
	ctx := context.Background()

	// Initialize sandbox manager (optional - works without it).
	sandboxMgr := initSandboxManager()

	agent, err := buildAgent(ctx, sandboxMgr)
	if err != nil {
		log.Fatalf("failed to build agent: %v", err)
	}

	runner := adk.NewRunner(ctx, adk.RunnerConfig{
		Agent:           agent,
		EnableStreaming: true,
		CheckPointStore: store.NewInMemoryStore(),
	})

	sessionDir := os.Getenv("SESSION_DIR")
	if sessionDir == "" {
		sessionDir = "./data/sessions"
	}

	workspaceDir := os.Getenv("WORKSPACE_DIR")
	if workspaceDir == "" {
		workspaceDir = "./data/workspace"
	}

	store, err := mem.NewStore(sessionDir)
	if err != nil {
		log.Fatalf("failed to create session store: %v", err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	srv := server.New(server.Config{
		Runner:       runner,
		Store:        store,
		WorkspaceDir: workspaceDir,
		Port:         port,
		SandboxMgr:   sandboxMgr,
	})

	log.Printf("starting server on http://localhost:%s", port)
	srv.Spin()
}

func initSandboxManager() *sandboxpkg.Manager {
	apiURL := os.Getenv("SANDBOX_API_URL")
	if apiURL == "" {
		apiURL = "http://sandbox-router-svc.agent-sandbox.svc.cluster.local:8080"
	}

	template := os.Getenv("SANDBOX_TEMPLATE")
	if template == "" {
		template = "python-runtime-sandbox"
	}

	namespace := os.Getenv("SANDBOX_NAMESPACE")
	if namespace == "" {
		namespace = "agent-sandbox"
	}

	mgr, err := sandboxpkg.NewManager(apiURL, template, namespace)
	if err != nil {
		log.Printf("sandbox: manager not available (sandbox features disabled): %v", err)
		return nil
	}

	log.Printf("sandbox: manager initialized (api=%s, template=%s, namespace=%s)", apiURL, template, namespace)
	return mgr
}
