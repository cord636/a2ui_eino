package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	sandboxpkg "agent/sandbox"
	"agent/tool"

	"github.com/cloudwego/hertz/pkg/app"
	hserver "github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/google/uuid"
	"github.com/hertz-contrib/sse"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"

	"agent/a2ui"
	"agent/mem"
	skillpkg "agent/skill"
)

// Config holds all dependencies for the HTTP server.
type Config struct {
	Runner       *adk.Runner
	Store        *mem.Store
	WorkspaceDir string
	ProjectRoot  string // root of the codebase the agent can explore
	ExamplesDir  string // root of the eino-examples repo (for example searches)
	Port         string
	SandboxMgr   *sandboxpkg.Manager
}

// Server wraps a Hertz HTTP server with the chat-with-doc routes.
type Server struct {
	cfg         Config
	renderMu    sync.RWMutex
	renderings  map[string][]*schema.Message
	skillMu     sync.RWMutex
	skillStates map[string][]string
	todoMu      sync.RWMutex
	todoStates  map[string][]a2ui.TaskTodo
}

// New creates a Server from the given config.
func New(cfg Config) *Server {
	return &Server{
		cfg:         cfg,
		renderings:  make(map[string][]*schema.Message),
		skillStates: make(map[string][]string),
		todoStates:  make(map[string][]a2ui.TaskTodo),
	}
}

// Spin starts the HTTP server (blocking).
func (s *Server) Spin() {
	h := hserver.Default(hserver.WithHostPorts(":" + s.cfg.Port))

	h.POST("/sessions", func(ctx context.Context, c *app.RequestContext) {
		id := uuid.New().String()
		if _, err := s.cfg.Store.GetOrCreate(id); err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		c.JSON(consts.StatusOK, map[string]string{"id": id})
	})

	h.GET("/sessions", func(ctx context.Context, c *app.RequestContext) {
		metas, err := s.cfg.Store.List()
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if metas == nil {
			metas = []mem.SessionMeta{}
		}
		c.JSON(consts.StatusOK, metas)
	})

	h.DELETE("/sessions/:id", func(ctx context.Context, c *app.RequestContext) {
		id := c.Param("id")
		if err := s.cfg.Store.Delete(id); err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		s.clearRenderState(id)
		s.clearSkillState(id)
		s.clearTodoState(id)
		if s.cfg.SandboxMgr != nil {
			s.cfg.SandboxMgr.Close(id)
		}
		c.Status(consts.StatusNoContent)
	})

	h.POST("/sessions/:id/chat", func(ctx context.Context, c *app.RequestContext) {
		s.handleChat(ctx, c)
	})

	h.GET("/sessions/:id/render", func(ctx context.Context, c *app.RequestContext) {
		s.handleRender(ctx, c)
	})

	h.POST("/sessions/:id/approve", func(ctx context.Context, c *app.RequestContext) {
		s.handleApprove(ctx, c)
	})

	h.GET("/sessions/:id/status", func(ctx context.Context, c *app.RequestContext) {
		s.handleSessionStatus(ctx, c)
	})

	h.POST("/sessions/:id/docs", func(ctx context.Context, c *app.RequestContext) {
		s.handleUpload(ctx, c)
	})

	h.Spin()
}

type chatRequest struct {
	Message string `json:"message"`
}

type approveRequest struct {
	Approved        bool                         `json:"approved"`
	Reason          string                       `json:"reason,omitempty"`
	SelectedOptions []string                     `json:"selectedOptions,omitempty"`
	CustomOption    string                       `json:"customOption,omitempty"`
	UserOption      string                       `json:"userOption,omitempty"`
	BatchAnswers    []batchFollowUpAnswerRequest `json:"batchAnswers,omitempty"`
}

type batchFollowUpAnswerRequest struct {
	SelectedOptions []string `json:"selectedOptions,omitempty"`
	CustomOption    string   `json:"customOption,omitempty"`
	UserOption      string   `json:"userOption,omitempty"`
}

type pendingBatchQuestionPayload struct {
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
}

type pendingInterruptPayload struct {
	Type           string                        `json:"type"`
	Description    string                        `json:"description,omitempty"`
	Question       string                        `json:"question,omitempty"`
	Options        []string                      `json:"options,omitempty"`
	BatchQuestions []pendingBatchQuestionPayload `json:"batchQuestions,omitempty"`
}

type sessionStatus struct {
	HasPendingApproval bool                     `json:"hasPendingApproval"`
	PendingInterrupt   *pendingInterruptPayload `json:"pendingInterrupt,omitempty"`
}

func (s *Server) handleRender(_ context.Context, c *app.RequestContext) {
	id := c.Param("id")
	sess, err := s.cfg.Store.GetOrCreate(id)
	if err != nil {
		c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	renderHistory := s.getRenderState(id, sess.GetMessages())
	var buf bytes.Buffer
	if err := a2ui.RenderHistoryWithPanels(&buf, id, renderHistory, s.getTodoState(id), s.getSkillState(id)); err != nil {
		c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	c.Data(consts.StatusOK, "application/x-ndjson", buf.Bytes())
}

func (s *Server) handleChat(ctx context.Context, c *app.RequestContext) {
	id := c.Param("id")

	body, _ := c.Body()
	var req chatRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Message == "" {
		c.JSON(consts.StatusBadRequest, map[string]string{"error": "message is required"})
		return
	}

	log.Printf("[chat] session=%s msg=%q", id, req.Message)

	sess, err := s.cfg.Store.GetOrCreate(id)
	if err != nil {
		c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	baseHistory := sess.GetMessages()

	userMsg := schema.UserMessage(req.Message)
	if appendErr := sess.Append(userMsg); appendErr != nil {
		log.Printf("warn: failed to persist user message: %v", appendErr)
	}
	s.appendRenderMessages(id, baseHistory, userMsg)

	// history is rendered in the UI; runMessages adds workspace context for the agent.
	history := sess.GetMessages()
	renderHistory := s.getRenderState(id, history)
	runMessages := s.buildRunMessages(id, history)

	log.Printf("[chat] session=%s running agent with %d messages (%d history + %d context)",
		id, len(runMessages), len(history), len(runMessages)-len(history))

	iter := s.cfg.Runner.Run(sandboxpkg.WithSessionID(ctx, id), runMessages, adk.WithCheckPointID(id))

	stream := sse.NewStream(c)
	defer func() { _ = c.Flush() }()

	// Send a keep-alive ping every 5 s so the SSE connection isn't dropped
	// by Hertz or browser timeouts while the agent is processing tool results.
	kaStop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-kaStop:
				return
			case <-ticker.C:
				_ = stream.Publish(&sse.Event{Data: []byte{}})
				log.Printf("[chat] session=%s keep-alive ping sent", id)
			}
		}
	}()

	lastContent, interruptID, interruptType, interruptQuestion, interruptOptions, interruptBatch, finalMsgIdx, latestTodos, latestSkills, transcript, streamErr := a2ui.StreamToWriterWithPanels(
		&sseLineWriter{stream: stream},
		id,
		renderHistory,
		s.getTodoState(id),
		s.getSkillState(id),
		iter,
	)
	close(kaStop)
	if streamErr != nil {
		log.Printf("[chat] session=%s stream error: %v", id, streamErr)
	} else if interruptID != "" {
		log.Printf("[chat] session=%s interrupted: id=%s", id, interruptID)
		sess.SetPendingInterruptID(interruptID)
		sess.SetPendingInterruptMeta(interruptType, transcriptDescription(transcript), interruptQuestion, interruptOptions, interruptBatch)
		sess.SetMsgIdx(finalMsgIdx)
	} else {
		log.Printf("[chat] session=%s done, response=%d chars", id, len(lastContent))
		sess.ClearPendingInterruptMeta()
	}
	if latestTodos != nil {
		s.setTodoState(id, latestTodos)
	}
	if latestSkills != nil {
		s.setSkillState(id, latestSkills)
	}
	if len(transcript) > 0 {
		s.appendRenderMessages(id, nil, transcript...)
	}

	if lastContent != "" {
		assistantMsg := schema.AssistantMessage(lastContent, nil)
		if appendErr := sess.Append(assistantMsg); appendErr != nil {
			log.Printf("warn: failed to persist assistant message: %v", appendErr)
		}
	}
}

// buildRunMessages prepends a context message so the agent knows about the
// project root and the session workspace. This message is never stored in history.
func (s *Server) buildRunMessages(sessionID string, history []*schema.Message) []*schema.Message {
	var lines []string
	lines = append(lines, "[Context]")
	lines = append(lines,
		"IMPORTANT RULES:",
		"  1. Always use filesystem tools to look up real code before answering. Do not guess or make up information.",
		"  2. After using tools (even if they return no results), you MUST write a text response to the user summarizing what you found.",
		"  3. Never end your turn without a text response — tool calls alone are not sufficient.",
		"  4. When asked to build or test code, use the execute tool to run the command.",
		"     Each Go example has its own go.mod. To build an example, run:",
		"       cd <example-dir> && go build ./...",
		"     NEVER assume a build succeeded without actually running it.",
		"  5. When writing or editing a file and then claiming it compiles, you MUST run the build tool to verify.",
		"  6. If you need to use a skill, you MUST call the load_skills tool first. Do not assume any skill is already loaded.",
		"  7. When you need information from the user before continuing, call FollowUpTool instead of guessing.",
		"     For FollowUpTool:",
		"       - For one question, pass question and options.",
		"       - For multiple required questions in the same round, pass batchQuestions.",
		"       - Each question must be a clear Chinese question sentence.",
		"       - Every option must be a short Chinese declarative answer the user can directly choose.",
		"       - Do not put questions, numbering, or explanations inside options.",
		"       - The UI will let the user switch between questions and submit all answers together.",
	)

	if skillMetas, err := skillpkg.ListSkillMetadata(); err == nil && len(skillMetas) > 0 {
		lines = append(lines, "Available skill metadata:")
		for _, meta := range skillMetas {
			if meta.Description != "" {
				lines = append(lines, fmt.Sprintf("  - %s: %s", meta.Name, meta.Description))
				continue
			}
			lines = append(lines, "  - "+meta.Name)
		}
		lines = append(lines,
			"  These entries expose skill metadata only.",
			"  To fully load and follow a skill, call load_skills with the required skill names first.",
		)
	}

	if s.cfg.ProjectRoot != "" {
		lines = append(lines,
			fmt.Sprintf("Project root: %s", s.cfg.ProjectRoot),
			"  IMPORTANT: Always pass the project root as the path argument when using filesystem tools.",
			fmt.Sprintf("  - grep(pattern=\"...\", path=\"%s\")", s.cfg.ProjectRoot),
			fmt.Sprintf("  - glob(pattern=\"%s/**/*.go\")", s.cfg.ProjectRoot),
			fmt.Sprintf("  - read_file(file_path=\"%s/some/file.go\")", s.cfg.ProjectRoot),
			"  grep and glob recurse into ALL subdirectories under the given path.",
			"  Top-level subdirectories of the project root:",
		)
		if entries, err := os.ReadDir(s.cfg.ProjectRoot); err == nil {
			for _, e := range entries {
				if e.IsDir() {
					lines = append(lines, "    - "+filepath.Join(s.cfg.ProjectRoot, e.Name())+"/")
				}
			}
		}
		lines = append(lines, "  Use these tools to read actual source code before answering questions about the codebase.")
	}

	if s.cfg.ExamplesDir != "" && s.cfg.ExamplesDir != s.cfg.ProjectRoot {
		lines = append(lines,
			fmt.Sprintf("eino-examples directory: %s", s.cfg.ExamplesDir),
			"  When the user asks about examples or sample code, search here specifically:",
			fmt.Sprintf("  - grep(pattern=\"...\", path=\"%s\")", s.cfg.ExamplesDir),
			fmt.Sprintf("  - glob(pattern=\"%s/**/*.go\")", s.cfg.ExamplesDir),
		)
	}

	absWorkDir, err := filepath.Abs(filepath.Join(s.cfg.WorkspaceDir, sessionID))
	if err == nil {
		entries, _ := os.ReadDir(absWorkDir)
		var uploadedFiles []string
		for _, e := range entries {
			if !e.IsDir() {
				uploadedFiles = append(uploadedFiles, filepath.Join(absWorkDir, e.Name()))
			}
		}
		if len(uploadedFiles) > 0 {
			lines = append(lines,
				fmt.Sprintf("Session workspace: %s", absWorkDir),
				"  Uploaded files:",
			)
			for _, f := range uploadedFiles {
				lines = append(lines, "    - "+f)
			}
		}
	}

	ctx := strings.Join(lines, "\n")
	runMessages := make([]*schema.Message, 0, len(history)+1)
	runMessages = append(runMessages, schema.UserMessage(ctx))
	runMessages = append(runMessages, history...)
	return runMessages
}

func (s *Server) handleUpload(ctx context.Context, c *app.RequestContext) {
	id := c.Param("id")

	absWorkDir, err := filepath.Abs(filepath.Join(s.cfg.WorkspaceDir, id))
	if err != nil {
		c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := os.MkdirAll(absWorkDir, 0o755); err != nil {
		c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(consts.StatusBadRequest, map[string]string{"error": "file field is required"})
		return
	}

	dst := filepath.Join(absWorkDir, filepath.Base(fileHeader.Filename))
	if err := c.SaveUploadedFile(fileHeader, dst); err != nil {
		c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	c.JSON(consts.StatusOK, map[string]string{
		"name": fileHeader.Filename,
		"path": dst,
	})
}

// handleApprove resumes an interrupted agent run with the user's approval decision.
// The agent must have been interrupted earlier in this session (via the approval
// middleware). The session ID is used as the checkpoint ID.
func (s *Server) handleApprove(ctx context.Context, c *app.RequestContext) {
	id := c.Param("id")

	sess, err := s.cfg.Store.GetOrCreate(id)
	if err != nil {
		c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	interruptID := sess.GetPendingInterruptID()
	if interruptID == "" {
		c.JSON(consts.StatusBadRequest, map[string]string{"error": "no pending interrupt for this session"})
		return
	}

	body, _ := c.Body()
	var req approveRequest
	if err := json.Unmarshal(body, &req); err != nil {
		c.JSON(consts.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	var reason *string
	if req.Reason != "" {
		reason = &req.Reason
	}
	interruptType, _, question, options, batchQuestions := sess.GetPendingInterruptMeta()

	var result any
	switch interruptType {
	case "follow_up":
		if len(batchQuestions) > 0 {
			if len(req.BatchAnswers) != len(batchQuestions) {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "all batch follow-up answers are required"})
				return
			}
			questions := make([]tool.BatchFollowUpQuestion, 0, len(batchQuestions))
			for i, item := range batchQuestions {
				answer := strings.TrimSpace(req.BatchAnswers[i].UserOption)
				if answer == "" {
					c.JSON(consts.StatusBadRequest, map[string]string{"error": "all batch follow-up answers are required"})
					return
				}
				questions = append(questions, tool.BatchFollowUpQuestion{
					Question:        item.Question,
					Options:         append([]string(nil), item.Options...),
					SelectedOptions: append([]string(nil), req.BatchAnswers[i].SelectedOptions...),
					CustomOption:    strings.TrimSpace(req.BatchAnswers[i].CustomOption),
					UserOption:      answer,
				})
			}
			result = &tool.BatchFollowUpInfo{Questions: questions}
			break
		}
		answer := strings.TrimSpace(req.UserOption)
		if answer == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "user answer is required"})
			return
		}
		result = &tool.FollowUpInfo{
			Question:        question,
			Options:         append([]string(nil), options...),
			SelectedOptions: append([]string(nil), req.SelectedOptions...),
			CustomOption:    strings.TrimSpace(req.CustomOption),
			UserOption:      answer,
		}
	default:
		result = &tool.ApprovalResult{Approved: req.Approved, DisapproveReason: reason}
	}

	iter, err := s.cfg.Runner.ResumeWithParams(sandboxpkg.WithSessionID(ctx, id), id, &adk.ResumeParams{
		Targets: map[string]any{interruptID: result},
	})
	if err != nil {
		c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// Clear the pending interrupt immediately so a double-approve returns 400.
	sess.SetPendingInterruptID("")
	sess.ClearPendingInterruptMeta()

	log.Printf("[approve] session=%s interruptID=%s approved=%v", id, interruptID, req.Approved)

	stream := sse.NewStream(c)
	defer func() { _ = c.Flush() }()

	kaStop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-kaStop:
				return
			case <-ticker.C:
				_ = stream.Publish(&sse.Event{Data: []byte{}})
			}
		}
	}()

	lastContent, newInterruptID, newInterruptType, newInterruptQuestion, newInterruptOptions, newInterruptBatch, finalMsgIdx, latestTodos, latestSkills, transcript, streamErr := a2ui.StreamContinueWithPanels(
		&sseLineWriter{stream: stream},
		id,
		sess.GetMsgIdx(),
		s.getTodoState(id),
		s.getSkillState(id),
		iter,
	)
	close(kaStop)
	if streamErr != nil {
		log.Printf("[approve] session=%s stream error: %v", id, streamErr)
	} else if newInterruptID != "" {
		log.Printf("[approve] session=%s re-interrupted: id=%s", id, newInterruptID)
		sess.SetPendingInterruptID(newInterruptID)
		sess.SetPendingInterruptMeta(newInterruptType, transcriptDescription(transcript), newInterruptQuestion, newInterruptOptions, newInterruptBatch)
		sess.SetMsgIdx(finalMsgIdx)
	} else {
		log.Printf("[approve] session=%s done, response=%d chars", id, len(lastContent))
		sess.ClearPendingInterruptMeta()
	}
	if latestTodos != nil {
		s.setTodoState(id, latestTodos)
	}
	if latestSkills != nil {
		s.setSkillState(id, latestSkills)
	}
	if len(transcript) > 0 {
		s.appendRenderMessages(id, nil, transcript...)
	}

	if lastContent != "" {
		assistantMsg := schema.AssistantMessage(lastContent, nil)
		if appendErr := sess.Append(assistantMsg); appendErr != nil {
			log.Printf("warn: failed to persist assistant message: %v", appendErr)
		}
	}
}

func (s *Server) handleSessionStatus(_ context.Context, c *app.RequestContext) {
	id := c.Param("id")

	sess, err := s.cfg.Store.GetOrCreate(id)
	if err != nil {
		c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	c.JSON(consts.StatusOK, sessionStatus{
		HasPendingApproval: sess.GetPendingInterruptID() != "",
		PendingInterrupt:   s.pendingInterruptPayload(sess),
	})
}

func (s *Server) pendingInterruptPayload(sess *mem.Session) *pendingInterruptPayload {
	kind, desc, question, options, batchQuestions := sess.GetPendingInterruptMeta()
	if kind == "" && desc == "" && question == "" && len(options) == 0 && len(batchQuestions) == 0 {
		return nil
	}
	payload := &pendingInterruptPayload{
		Type:        kind,
		Description: desc,
		Question:    question,
		Options:     options,
	}
	if len(batchQuestions) > 0 {
		payload.BatchQuestions = make([]pendingBatchQuestionPayload, 0, len(batchQuestions))
		for _, item := range batchQuestions {
			payload.BatchQuestions = append(payload.BatchQuestions, pendingBatchQuestionPayload{
				Question: item.Question,
				Options:  append([]string(nil), item.Options...),
			})
		}
	}
	return payload
}

func transcriptDescription(transcript []*schema.Message) string {
	for i := len(transcript) - 1; i >= 0; i-- {
		msg := transcript[i]
		if msg != nil && msg.Role == "approval_needed" && msg.Content != "" {
			return msg.Content
		}
	}
	return ""
}

// sseLineWriter implements io.Writer, buffering until a newline is found,
// then publishing each complete line as an SSE event (without the trailing newline).
type sseLineWriter struct {
	stream *sse.Stream
	buf    []byte
}

func (w *sseLineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		idx := -1
		for i, b := range w.buf {
			if b == '\n' {
				idx = i
				break
			}
		}
		if idx < 0 {
			break
		}
		line := w.buf[:idx]
		w.buf = w.buf[idx+1:]
		if len(line) == 0 {
			continue
		}
		if err := w.stream.Publish(&sse.Event{Data: line}); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

func (s *Server) getRenderState(sessionID string, base []*schema.Message) []*schema.Message {
	s.renderMu.Lock()
	defer s.renderMu.Unlock()

	if existing, ok := s.renderings[sessionID]; ok {
		result := make([]*schema.Message, len(existing))
		copy(result, existing)
		return result
	}

	result := make([]*schema.Message, len(base))
	copy(result, base)
	s.renderings[sessionID] = result
	return result
}

func (s *Server) appendRenderMessages(sessionID string, base []*schema.Message, msgs ...*schema.Message) {
	s.renderMu.Lock()
	defer s.renderMu.Unlock()

	if _, ok := s.renderings[sessionID]; !ok {
		initial := make([]*schema.Message, len(base))
		copy(initial, base)
		s.renderings[sessionID] = initial
	}

	for _, msg := range msgs {
		if msg == nil {
			continue
		}
		s.renderings[sessionID] = append(s.renderings[sessionID], msg)
	}
}

func (s *Server) clearRenderState(sessionID string) {
	s.renderMu.Lock()
	defer s.renderMu.Unlock()
	delete(s.renderings, sessionID)
}

func (s *Server) getSkillState(sessionID string) []string {
	s.skillMu.RLock()
	defer s.skillMu.RUnlock()

	skills := s.skillStates[sessionID]
	if len(skills) == 0 {
		return nil
	}
	dst := make([]string, len(skills))
	copy(dst, skills)
	return dst
}

func (s *Server) setSkillState(sessionID string, loadedSkills []string) {
	s.skillMu.Lock()
	defer s.skillMu.Unlock()

	if len(loadedSkills) == 0 {
		delete(s.skillStates, sessionID)
		return
	}

	seen := map[string]bool{}
	merged := make([]string, 0, len(s.skillStates[sessionID])+len(loadedSkills))
	for _, name := range s.skillStates[sessionID] {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		merged = append(merged, name)
	}
	for _, name := range loadedSkills {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		merged = append(merged, name)
	}
	s.skillStates[sessionID] = merged
}

func (s *Server) clearSkillState(sessionID string) {
	s.skillMu.Lock()
	defer s.skillMu.Unlock()
	delete(s.skillStates, sessionID)
}

func (s *Server) getTodoState(sessionID string) []a2ui.TaskTodo {
	s.todoMu.RLock()
	defer s.todoMu.RUnlock()

	todos := s.todoStates[sessionID]
	if len(todos) == 0 {
		return nil
	}
	dst := make([]a2ui.TaskTodo, len(todos))
	copy(dst, todos)
	return dst
}

func (s *Server) setTodoState(sessionID string, todos []a2ui.TaskTodo) {
	s.todoMu.Lock()
	defer s.todoMu.Unlock()

	if len(todos) == 0 {
		delete(s.todoStates, sessionID)
		return
	}
	dst := make([]a2ui.TaskTodo, len(todos))
	copy(dst, todos)
	s.todoStates[sessionID] = dst
}

func (s *Server) clearTodoState(sessionID string) {
	s.todoMu.Lock()
	defer s.todoMu.Unlock()
	delete(s.todoStates, sessionID)
}
