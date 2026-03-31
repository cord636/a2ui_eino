package sandbox

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"

	sandbox "sigs.k8s.io/agent-sandbox/clients/go/sandbox"
)

// contextKey is used to store the session ID in context.
type contextKey struct{}

// WithSessionID returns a context with the session ID stored.
func WithSessionID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, contextKey{}, id)
}

// SessionIDFromContext extracts the session ID from context.
func SessionIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(contextKey{}).(string)
	return v
}

// Manager manages sandbox instances per session using an in-memory map.
// Each session maps to exactly one SandboxClaim.
type Manager struct {
	mu        sync.Mutex
	client    *sandbox.Client
	sessions  map[string]*sandbox.Sandbox // sessionID → sandbox handle
	template  string
	namespace string
}

// NewManager creates a sandbox Manager. If initialization fails (e.g. no K8s
// access), it returns a non-nil error.
func NewManager(apiURL, template, namespace string) (*Manager, error) {
	client, err := sandbox.NewClient(context.Background(), sandbox.Options{
		APIURL:       apiURL,
		TemplateName: template,
		Namespace:    namespace,
		Quiet:        true,
	})
	if err != nil {
		return nil, fmt.Errorf("sandbox: failed to create client: %w", err)
	}

	return &Manager{
		client:    client,
		sessions:  make(map[string]*sandbox.Sandbox),
		template:  template,
		namespace: namespace,
	}, nil
}

// RunCommand lazily creates a sandbox for the session and executes the command.
func (m *Manager) RunCommand(ctx context.Context, sessionID, command string) (string, error) {
	sb, err := m.getOrCreate(ctx, sessionID)
	if err != nil {
		return "", fmt.Errorf("sandbox: failed to get sandbox for session %s: %w", sessionID, err)
	}

	result, err := sb.Run(ctx, command)
	if err != nil {
		return "", fmt.Errorf("sandbox: command execution failed: %w", err)
	}

	return formatResult(result), nil
}

// Close destroys the sandbox associated with the given session.
func (m *Manager) Close(sessionID string) {
	m.mu.Lock()
	sb, ok := m.sessions[sessionID]
	delete(m.sessions, sessionID)
	m.mu.Unlock()

	if ok && sb != nil {
		if err := sb.Close(context.Background()); err != nil {
			log.Printf("sandbox: failed to close sandbox for session %s: %v", sessionID, err)
		}
	}
}

// CloseAll destroys all managed sandboxes.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	sessions := m.sessions
	m.sessions = make(map[string]*sandbox.Sandbox)
	m.mu.Unlock()

	for id, sb := range sessions {
		if err := sb.Close(context.Background()); err != nil {
			log.Printf("sandbox: failed to close sandbox for session %s: %v", id, err)
		}
	}
}

// getOrCreate returns the cached sandbox or creates a new one.
func (m *Manager) getOrCreate(ctx context.Context, sessionID string) (*sandbox.Sandbox, error) {
	m.mu.Lock()
	if sb, ok := m.sessions[sessionID]; ok && sb.IsReady() {
		m.mu.Unlock()
		return sb, nil
	}
	m.mu.Unlock()

	// Create outside lock (may take up to 180s).
	sb, err := m.client.CreateSandbox(ctx, m.template, m.namespace)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	// Another goroutine may have created it first.
	if existing, ok := m.sessions[sessionID]; ok && existing.IsReady() {
		m.mu.Unlock()
		sb.Close(context.Background())
		return existing, nil
	}
	m.sessions[sessionID] = sb
	m.mu.Unlock()

	log.Printf("sandbox: created sandbox for session %s (claim: %s)", sessionID, sb.ClaimName())
	return sb, nil
}

func formatResult(r *sandbox.ExecutionResult) string {
	var b strings.Builder
	if r.Stdout != "" {
		b.WriteString(r.Stdout)
	}
	if r.Stderr != "" {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("[stderr]\n")
		b.WriteString(r.Stderr)
	}
	if r.ExitCode != 0 {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "[exit code: %d]", r.ExitCode)
	}
	if b.Len() == 0 {
		return "(no output)"
	}
	return b.String()
}
