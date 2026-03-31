package a2ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"

	skillpkg "agent/skill"
	agenttool "agent/tool"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"
)

const (
	toolCallRole       schema.RoleType = "tool_call"
	toolResultRole     schema.RoleType = "tool_result"
	approvalNeededRole schema.RoleType = "approval_needed"
)

func RenderHistory(w io.Writer, sessionID string, history []*schema.Message) error {
	return RenderHistoryWithPanels(w, sessionID, history, nil, nil)
}

func RenderHistoryWithTodos(w io.Writer, sessionID string, history []*schema.Message, todos []TaskTodo) error {
	return RenderHistoryWithPanels(w, sessionID, history, todos, nil)
}

func RenderHistoryWithPanels(w io.Writer, sessionID string, history []*schema.Message, todos []TaskTodo, loadedSkills []string) error {
	chatSurfaceID := "chat-" + sessionID
	todosSurfaceID := "todos-" + sessionID
	skillsSurfaceID := "skills-" + sessionID
	rootChildren := make([]string, 0, len(history))
	for i := range history {
		rootChildren = append(rootChildren, fmt.Sprintf("msg-%d-card", i))
	}

	if err := emit(w, Message{
		BeginRendering: &BeginRenderingMsg{
			SurfaceID: chatSurfaceID,
			CatalogID: StandardCatalogID,
			Root:      "root-col",
		},
	}); err != nil {
		return err
	}

	if err := emit(w, Message{
		BeginRendering: &BeginRenderingMsg{
			SurfaceID: todosSurfaceID,
			CatalogID: StandardCatalogID,
			Root:      "todos-root",
		},
	}); err != nil {
		return err
	}
	if err := emit(w, Message{
		BeginRendering: &BeginRenderingMsg{
			SurfaceID: skillsSurfaceID,
			CatalogID: StandardCatalogID,
			Root:      "skills-root",
		},
	}); err != nil {
		return err
	}

	if err := emitHistory(w, chatSurfaceID, history, rootChildren); err != nil {
		return err
	}
	if err := emitTaskTodosSurface(w, todosSurfaceID, todos); err != nil {
		return err
	}
	return emitSkillsSurface(w, skillsSurfaceID, loadedSkills)
}

func StreamToWriter(w io.Writer, sessionID string, history []*schema.Message, events *adk.AsyncIterator[*adk.AgentEvent]) (string, string, int, []TaskTodo, []*schema.Message, error) {
	lastContent, interruptID, _, _, _, _, msgIdx, todos, _, transcript, err := StreamToWriterWithPanels(w, sessionID, history, nil, nil, events)
	return lastContent, interruptID, msgIdx, todos, transcript, err
}

func StreamToWriterWithTodos(w io.Writer, sessionID string, history []*schema.Message, todos []TaskTodo, events *adk.AsyncIterator[*adk.AgentEvent]) (string, string, int, []TaskTodo, []*schema.Message, error) {
	lastContent, interruptID, _, _, _, _, msgIdx, latestTodos, _, transcript, err := StreamToWriterWithPanels(w, sessionID, history, todos, nil, events)
	return lastContent, interruptID, msgIdx, latestTodos, transcript, err
}

func StreamToWriterWithPanels(w io.Writer, sessionID string, history []*schema.Message, todos []TaskTodo, loadedSkills []string, events *adk.AsyncIterator[*adk.AgentEvent]) (string, string, string, string, []string, []agenttool.BatchFollowUpQuestion, int, []TaskTodo, []string, []*schema.Message, error) {
	chatSurfaceID := "chat-" + sessionID
	todosSurfaceID := "todos-" + sessionID
	skillsSurfaceID := "skills-" + sessionID

	rootChildren := make([]string, 0, len(history))
	for i := range history {
		rootChildren = append(rootChildren, fmt.Sprintf("msg-%d-card", i))
	}

	if err := emit(w, Message{
		BeginRendering: &BeginRenderingMsg{
			SurfaceID: chatSurfaceID,
			CatalogID: StandardCatalogID,
			Root:      "root-col",
		},
	}); err != nil {
		return "", "", "", "", nil, nil, 0, nil, nil, nil, err
	}
	if err := emit(w, Message{
		BeginRendering: &BeginRenderingMsg{
			SurfaceID: todosSurfaceID,
			CatalogID: StandardCatalogID,
			Root:      "todos-root",
		},
	}); err != nil {
		return "", "", "", "", nil, nil, 0, nil, nil, nil, err
	}
	if err := emit(w, Message{
		BeginRendering: &BeginRenderingMsg{
			SurfaceID: skillsSurfaceID,
			CatalogID: StandardCatalogID,
			Root:      "skills-root",
		},
	}); err != nil {
		return "", "", "", "", nil, nil, 0, nil, nil, nil, err
	}
	if err := emitHistory(w, chatSurfaceID, history, rootChildren); err != nil {
		return "", "", "", "", nil, nil, 0, nil, nil, nil, err
	}
	if err := emitTaskTodosSurface(w, todosSurfaceID, todos); err != nil {
		return "", "", "", "", nil, nil, 0, nil, nil, nil, err
	}
	if err := emitSkillsSurface(w, skillsSurfaceID, loadedSkills); err != nil {
		return "", "", "", "", nil, nil, 0, nil, nil, nil, err
	}

	msgIdx := len(history)
	lastContent, interruptID, interruptType, interruptQuestion, interruptOptions, interruptBatch, todos, latestSkills, transcript, err := streamEvents(w, chatSurfaceID, todosSurfaceID, skillsSurfaceID, loadedSkills, &rootChildren, &msgIdx, events)
	return lastContent, interruptID, interruptType, interruptQuestion, interruptOptions, interruptBatch, msgIdx, todos, latestSkills, transcript, err
}

func StreamContinue(w io.Writer, sessionID string, startMsgIdx int, events *adk.AsyncIterator[*adk.AgentEvent]) (string, string, int, []TaskTodo, []*schema.Message, error) {
	lastContent, interruptID, _, _, _, _, msgIdx, todos, _, transcript, err := StreamContinueWithPanels(w, sessionID, startMsgIdx, nil, nil, events)
	return lastContent, interruptID, msgIdx, todos, transcript, err
}

func StreamContinueWithTodos(w io.Writer, sessionID string, startMsgIdx int, todos []TaskTodo, events *adk.AsyncIterator[*adk.AgentEvent]) (string, string, int, []TaskTodo, []*schema.Message, error) {
	lastContent, interruptID, _, _, _, _, msgIdx, latestTodos, _, transcript, err := StreamContinueWithPanels(w, sessionID, startMsgIdx, todos, nil, events)
	return lastContent, interruptID, msgIdx, latestTodos, transcript, err
}

func StreamContinueWithPanels(w io.Writer, sessionID string, startMsgIdx int, todos []TaskTodo, loadedSkills []string, events *adk.AsyncIterator[*adk.AgentEvent]) (string, string, string, string, []string, []agenttool.BatchFollowUpQuestion, int, []TaskTodo, []string, []*schema.Message, error) {
	chatSurfaceID := "chat-" + sessionID
	todosSurfaceID := "todos-" + sessionID
	skillsSurfaceID := "skills-" + sessionID
	rootChildren := make([]string, startMsgIdx)
	for i := range rootChildren {
		rootChildren[i] = fmt.Sprintf("msg-%d-card", i)
	}

	if err := emitTaskTodosSurface(w, todosSurfaceID, todos); err != nil {
		return "", "", "", "", nil, nil, 0, nil, nil, nil, err
	}
	if err := emitSkillsSurface(w, skillsSurfaceID, loadedSkills); err != nil {
		return "", "", "", "", nil, nil, 0, nil, nil, nil, err
	}

	msgIdx := startMsgIdx
	lastContent, interruptID, interruptType, interruptQuestion, interruptOptions, interruptBatch, todos, latestSkills, transcript, err := streamEvents(w, chatSurfaceID, todosSurfaceID, skillsSurfaceID, loadedSkills, &rootChildren, &msgIdx, events)
	return lastContent, interruptID, interruptType, interruptQuestion, interruptOptions, interruptBatch, msgIdx, todos, latestSkills, transcript, err
}

func RenderTodos(w io.Writer, sessionID string, todos []TaskTodo) error {
	return emitTaskTodosSurface(w, "todos-"+sessionID, todos)
}

func RenderSkills(w io.Writer, sessionID string, loadedSkills []string) error {
	return emitSkillsSurface(w, "skills-"+sessionID, loadedSkills)
}

func streamEvents(w io.Writer, surfaceID, todosSurfaceID, skillsSurfaceID string, currentSkills []string, rootChildren *[]string, msgIdx *int, events *adk.AsyncIterator[*adk.AgentEvent]) (string, string, string, string, []string, []agenttool.BatchFollowUpQuestion, []TaskTodo, []string, []*schema.Message, error) {
	var lastContent strings.Builder
	var interruptID string
	var interruptType string
	var interruptQuestion string
	var interruptOptions []string
	var interruptBatch []agenttool.BatchFollowUpQuestion
	var latestTodos []TaskTodo
	latestSkills := cloneSkillNames(currentSkills)
	var transcript []*schema.Message

	for {
		event, ok := events.Next()
		if !ok {
			break
		}

		if event.Err != nil {
			_ = emitToolChip(w, surfaceID, rootChildren, msgIdx, "error", event.Err.Error())
			transcript = append(transcript, uiMessage(toolResultRole, event.Err.Error()))
			return lastContent.String(), "", "", "", nil, nil, latestTodos, latestSkills, transcript, event.Err
		}

		if event.Action != nil && event.Action.Interrupted != nil {
			ictxs := event.Action.Interrupted.InterruptContexts
			var desc string
			for _, ic := range ictxs {
				if ic.IsRootCause {
					interruptID = ic.ID
					desc = fmt.Sprintf("%v", ic.Info)
					interruptType, interruptQuestion, interruptOptions, interruptBatch = interruptDetails(ic.Info)
					break
				}
			}
			if interruptID == "" && len(ictxs) > 0 {
				interruptID = ictxs[0].ID
				desc = fmt.Sprintf("%v", ictxs[0].Info)
				interruptType, interruptQuestion, interruptOptions, interruptBatch = interruptDetails(ictxs[0].Info)
			}
			_ = emitToolChip(w, surfaceID, rootChildren, msgIdx, "approval needed", desc)
			transcript = append(transcript, uiMessage(approvalNeededRole, desc))
			break
		}

		hasOutput := event.Output != nil && event.Output.MessageOutput != nil
		hasExit := event.Action != nil && event.Action.Exit
		if !hasOutput {
			if hasExit {
				break
			}
			continue
		}

		mo := event.Output.MessageOutput
		role := mo.Role
		if role == "" && mo.Message != nil {
			role = mo.Message.Role
		}

		switch role {
		case schema.Tool:
			content := drainToolResult(mo)
			if todos, ok := parseUpdatedTodoListResult(content); ok {
				latestTodos = cloneTodos(todos)
				_ = emitTaskTodosSurface(w, todosSurfaceID, todos)
			}
			if loadedSkills := skillpkg.ExtractLoadedSkillNames(content); len(loadedSkills) > 0 {
				latestSkills = mergeSkillNames(latestSkills, loadedSkills)
				_ = emitSkillsSurface(w, skillsSurfaceID, latestSkills)
			}
			_ = emitToolChip(w, surfaceID, rootChildren, msgIdx, "tool result", content)
			transcript = append(transcript, uiMessage(toolResultRole, content))

		default:
			if mo.IsStreaming && mo.MessageStream != nil {
				textIdx := *msgIdx
				cardID := fmt.Sprintf("msg-%d-card", textIdx)
				colID := fmt.Sprintf("msg-%d-col", textIdx)
				roleID := fmt.Sprintf("msg-%d-role", textIdx)
				contentID := fmt.Sprintf("msg-%d-content", textIdx)
				dataPath := fmt.Sprintf("/messages/msg-%d", textIdx)

				nameByIdx := map[int]string{}
				argsByIdx := map[int]*strings.Builder{}
				var tcOrder []int
				seenTCIdx := map[int]bool{}

				var shellEmitted bool
				var accContent strings.Builder

				for {
					chunk, recvErr := mo.MessageStream.Recv()
					if errors.Is(recvErr, io.EOF) {
						break
					}
					if recvErr != nil {
						log.Printf("[a2ui] stream recv error: %v", recvErr)
						break
					}

					for _, tc := range chunk.ToolCalls {
						idx := 0
						if tc.Index != nil {
							idx = *tc.Index
						}
						if !seenTCIdx[idx] {
							seenTCIdx[idx] = true
							tcOrder = append(tcOrder, idx)
						}
						if tc.Function.Name != "" && nameByIdx[idx] == "" {
							nameByIdx[idx] = tc.Function.Name
						}
						if tc.Function.Arguments != "" {
							if argsByIdx[idx] == nil {
								argsByIdx[idx] = &strings.Builder{}
							}
							argsByIdx[idx].WriteString(tc.Function.Arguments)
						}
					}

					if chunk.Content != "" {
						if !shellEmitted {
							*rootChildren = append(*rootChildren, cardID)
							*msgIdx++
							if shellErr := emitMessageShell(w, surfaceID, *rootChildren, cardID, colID, roleID, contentID, dataPath, roleToLabel(role)); shellErr != nil {
								return lastContent.String(), "", "", "", nil, nil, latestTodos, latestSkills, transcript, shellErr
							}
							shellEmitted = true
						}
						accContent.WriteString(chunk.Content)
						if dataErr := emitDataUpdate(w, surfaceID, dataPath, "content", accContent.String()); dataErr != nil {
							return lastContent.String(), "", "", "", nil, nil, latestTodos, latestSkills, transcript, dataErr
						}
					}
				}

				var toolCalls []toolCallInfo
				for _, i := range tcOrder {
					name := nameByIdx[i]
					if name == "" {
						continue
					}
					args := ""
					if ab := argsByIdx[i]; ab != nil {
						args = ab.String()
					}
					toolCalls = append(toolCalls, toolCallInfo{Name: name, Args: args})
				}

				for _, tc := range toolCalls {
					if tc.Name == "write_todos" {
						if todos, ok := parseWriteTodosArgs(tc.Args); ok {
							latestTodos = cloneTodos(todos)
							_ = emitTaskTodosSurface(w, todosSurfaceID, todos)
						}
					}
					_ = emitToolChip(w, surfaceID, rootChildren, msgIdx, "tool call", formatToolCall(tc))
					transcript = append(transcript, uiMessage(toolCallRole, formatToolCall(tc)))
				}
				if shellEmitted {
					lastContent.Reset()
					lastContent.WriteString(accContent.String())
					transcript = append(transcript, schema.AssistantMessage(accContent.String(), nil))
				}
			} else if mo.Message != nil {
				msg := mo.Message

				for _, tc := range msg.ToolCalls {
					if tc.Function.Name == "write_todos" {
						if todos, ok := parseWriteTodosArgs(tc.Function.Arguments); ok {
							latestTodos = cloneTodos(todos)
							_ = emitTaskTodosSurface(w, todosSurfaceID, todos)
						}
					}
					_ = emitToolChip(w, surfaceID, rootChildren, msgIdx, "tool call", formatToolCall(toolCallInfo{
						Name: tc.Function.Name,
						Args: tc.Function.Arguments,
					}))
					transcript = append(transcript, uiMessage(toolCallRole, formatToolCall(toolCallInfo{
						Name: tc.Function.Name,
						Args: tc.Function.Arguments,
					})))
				}
				if msg.Content != "" {
					if err := emitTextCard(w, surfaceID, rootChildren, msgIdx, roleToLabel(role), msg.Content); err != nil {
						return lastContent.String(), "", "", "", nil, nil, latestTodos, latestSkills, transcript, err
					}
					lastContent.Reset()
					lastContent.WriteString(msg.Content)
					transcript = append(transcript, schema.AssistantMessage(msg.Content, nil))
				}
			}
		}

		if hasExit {
			break
		}
	}

	return lastContent.String(), interruptID, interruptType, interruptQuestion, interruptOptions, interruptBatch, latestTodos, latestSkills, transcript, nil
}

func interruptDetails(info any) (string, string, []string, []agenttool.BatchFollowUpQuestion) {
	switch typed := info.(type) {
	case *agenttool.FollowUpInfo:
		return "follow_up", typed.Question, append([]string(nil), typed.Options...), nil
	case *agenttool.BatchFollowUpInfo:
		return "follow_up", "", nil, append([]agenttool.BatchFollowUpQuestion(nil), typed.Questions...)
	case *agenttool.ApprovalInfo:
		return "approval", "", nil, nil
	default:
		return "approval", "", nil, nil
	}
}

type toolCallInfo struct {
	Name string
	Args string
}

func consumeStream(stream *schema.StreamReader[*schema.Message]) (content string, toolCalls []toolCallInfo) {
	nameByIdx := map[int]string{}
	argsByIdx := map[int]*strings.Builder{}
	var order []int
	seenIdx := map[int]bool{}
	var buf strings.Builder

	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			log.Printf("[a2ui] stream recv error: %v", err)
			break
		}
		if chunk.Content != "" {
			buf.WriteString(chunk.Content)
		}
		for _, tc := range chunk.ToolCalls {
			idx := 0
			if tc.Index != nil {
				idx = *tc.Index
			}
			if !seenIdx[idx] {
				seenIdx[idx] = true
				order = append(order, idx)
			}
			if tc.Function.Name != "" && nameByIdx[idx] == "" {
				nameByIdx[idx] = tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				if argsByIdx[idx] == nil {
					argsByIdx[idx] = &strings.Builder{}
				}
				argsByIdx[idx].WriteString(tc.Function.Arguments)
			}
		}
	}

	for _, idx := range order {
		name := nameByIdx[idx]
		if name == "" {
			continue
		}
		args := ""
		if ab := argsByIdx[idx]; ab != nil {
			args = ab.String()
		}
		toolCalls = append(toolCalls, toolCallInfo{Name: name, Args: args})
	}
	return buf.String(), toolCalls
}

func drainToolResult(mo *adk.MessageVariant) string {
	if mo.IsStreaming && mo.MessageStream != nil {
		content, _ := consumeStream(mo.MessageStream)
		return content
	}
	if mo.Message != nil {
		return mo.Message.Content
	}
	return ""
}

func formatToolCall(tc toolCallInfo) string {
	text := "tool: " + tc.Name
	if tc.Args != "" {
		text += "\n" + tc.Args
	}
	return text
}

func emitTextCard(w io.Writer, surfaceID string, rootChildren *[]string, msgIdx *int, roleLabel, content string) error {
	idx := *msgIdx
	cardID := fmt.Sprintf("msg-%d-card", idx)
	colID := fmt.Sprintf("msg-%d-col", idx)
	roleID := fmt.Sprintf("msg-%d-role", idx)
	contentID := fmt.Sprintf("msg-%d-content", idx)
	dataPath := fmt.Sprintf("/messages/msg-%d", idx)

	*rootChildren = append(*rootChildren, cardID)
	*msgIdx++

	if err := emitMessageShell(w, surfaceID, *rootChildren, cardID, colID, roleID, contentID, dataPath, roleLabel); err != nil {
		return err
	}
	return emitDataUpdate(w, surfaceID, dataPath, "content", content)
}

func emitToolChip(w io.Writer, surfaceID string, rootChildren *[]string, msgIdx *int, kind, text string) error {
	idx := *msgIdx
	cardID := fmt.Sprintf("msg-%d-card", idx)
	colID := fmt.Sprintf("msg-%d-col", idx)
	labelID := fmt.Sprintf("msg-%d-label", idx)
	textID := fmt.Sprintf("msg-%d-text", idx)
	dataPath := fmt.Sprintf("/messages/msg-%d", idx)

	*rootChildren = append(*rootChildren, cardID)
	*msgIdx++

	display := text
	if shouldKeepFullToolText(kind, text) {
		display = text
	} else if kind != "approval needed" && len([]rune(display)) > 300 {
		display = string([]rune(display)[:300]) + "..."
	}

	if err := emit(w, Message{
		SurfaceUpdate: &SurfaceUpdateMsg{
			SurfaceID: surfaceID,
			Components: []Component{
				columnComponent("root-col", append([]string{}, *rootChildren...)),
				cardComponent(cardID, colID),
				columnComponent(colID, []string{labelID, textID}),
				textLiteralComponent(labelID, kind, "caption"),
				textBoundComponent(textID, dataPath+"/text", "body"),
			},
		},
	}); err != nil {
		return err
	}

	return emitDataUpdate(w, surfaceID, dataPath, "text", display)
}

func emitHistory(w io.Writer, surfaceID string, history []*schema.Message, rootChildren []string) error {
	comps := []Component{
		columnComponent("root-col", append([]string{}, rootChildren...)),
	}

	for i, msg := range history {
		cardID := fmt.Sprintf("msg-%d-card", i)
		colID := fmt.Sprintf("msg-%d-col", i)
		roleID := fmt.Sprintf("msg-%d-role", i)
		contentID := fmt.Sprintf("msg-%d-content", i)
		dataPath := fmt.Sprintf("/messages/msg-%d", i)

		comps = append(comps,
			cardComponent(cardID, colID),
			columnComponent(colID, []string{roleID, contentID}),
			textLiteralComponent(roleID, roleToLabel(msg.Role), "caption"),
			textBoundComponent(contentID, dataPath+"/content", "body"),
		)
	}

	if err := emit(w, Message{
		SurfaceUpdate: &SurfaceUpdateMsg{
			SurfaceID:  surfaceID,
			Components: comps,
		},
	}); err != nil {
		return err
	}

	for i, msg := range history {
		if err := emitDataUpdate(w, surfaceID, fmt.Sprintf("/messages/msg-%d", i), "content", msg.Content); err != nil {
			return err
		}
	}
	return nil
}

func emitMessageShell(w io.Writer, surfaceID string, rootChildren []string, cardID, colID, roleID, contentID, dataPath, roleLabel string) error {
	return emit(w, Message{
		SurfaceUpdate: &SurfaceUpdateMsg{
			SurfaceID: surfaceID,
			Components: []Component{
				columnComponent("root-col", append([]string{}, rootChildren...)),
				cardComponent(cardID, colID),
				columnComponent(colID, []string{roleID, contentID}),
				textLiteralComponent(roleID, roleLabel, "caption"),
				textBoundComponent(contentID, dataPath+"/content", "body"),
			},
		},
	})
}

func emitDataUpdate(w io.Writer, surfaceID, path, key, content string) error {
	return emit(w, Message{
		DataModelUpdate: &DataModelUpdateMsg{
			SurfaceID: surfaceID,
			Path:      path,
			Contents: []DataContent{
				{
					Key:         key,
					ValueString: content,
				},
			},
		},
	})
}

func emit(w io.Writer, msg Message) error {
	data, err := Encode(msg)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func emitTaskTodosSurface(w io.Writer, surfaceID string, todos []TaskTodo) error {
	children := []string{"todos-title-card"}
	components := []Component{
		cardComponent("todos-title-card", "todos-title-col"),
		columnComponent("todos-title-col", []string{"todos-kicker", "todos-heading", "todos-summary"}),
		textLiteralComponent("todos-kicker", "Live Task Board", "caption"),
		textLiteralComponent("todos-heading", "Task Todos", "h4"),
		textLiteralComponent("todos-summary", "Tasks extracted from the current workflow will appear here in real time.", "body"),
	}

	if len(todos) == 0 {
		children = append(children, "todos-empty-card")
		components = append(components,
			cardComponent("todos-empty-card", "todos-empty-col"),
			columnComponent("todos-empty-col", []string{"todos-empty-title", "todos-empty-detail"}),
			textLiteralComponent("todos-empty-title", "No Tasks Yet", "caption"),
			textLiteralComponent("todos-empty-detail", "任务开始后，这里会展示每个待办事项的进度。", "body"),
		)
	} else {
		for index, todo := range todos {
			prefix := fmt.Sprintf("todo-item-%d", index)
			children = append(children, prefix+"-card")
			components = append(components,
				cardComponent(prefix+"-card", prefix+"-col"),
				columnComponent(prefix+"-col", []string{prefix + "-title", prefix + "-detail", prefix + "-status"}),
				textLiteralComponent(prefix+"-title", todo.Content, "caption"),
				textLiteralComponent(prefix+"-detail", todo.detailText(), "body"),
				textLiteralComponent(prefix+"-status", todo.statusText(), "caption"),
			)
		}
	}

	components = append([]Component{columnComponent("todos-root", children)}, components...)

	if err := emit(w, Message{
		SurfaceUpdate: &SurfaceUpdateMsg{
			SurfaceID:  surfaceID,
			Components: components,
		},
	}); err != nil {
		return err
	}

	return nil
}

func emitSkillsSurface(w io.Writer, surfaceID string, loadedSkills []string) error {
	children := []string{"skills-title-card"}
	components := []Component{
		cardComponent("skills-title-card", "skills-title-col"),
		columnComponent("skills-title-col", []string{"skills-heading", "skills-summary"}),
		textLiteralComponent("skills-heading", "Skills", "h4"),
		textLiteralComponent("skills-summary", "已加载的技能会显示在这里。", "body"),
	}

	if len(loadedSkills) == 0 {
		children = append(children, "skills-empty-card")
		components = append(components,
			cardComponent("skills-empty-card", "skills-empty-col"),
			columnComponent("skills-empty-col", []string{"skills-empty-title"}),
			textLiteralComponent("skills-empty-title", "暂无已加载技能", "body"),
		)
	} else {
		for index, name := range loadedSkills {
			cardID := fmt.Sprintf("skill-item-%d-card", index)
			colID := fmt.Sprintf("skill-item-%d-col", index)
			nameID := fmt.Sprintf("skill-item-%d-name", index)
			children = append(children, cardID)
			components = append(components,
				cardComponent(cardID, colID),
				columnComponent(colID, []string{nameID}),
				textLiteralComponent(nameID, name, "body"),
			)
		}
	}

	components = append([]Component{columnComponent("skills-root", children)}, components...)

	return emit(w, Message{
		SurfaceUpdate: &SurfaceUpdateMsg{
			SurfaceID:  surfaceID,
			Components: components,
		},
	})
}

type TaskTodo struct {
	Content    string `json:"content"`
	ActiveForm string `json:"activeForm"`
	Status     string `json:"status"`
}

type taskTodosPayload struct {
	Todos []TaskTodo `json:"todos"`
}

func (t TaskTodo) detailText() string {
	if t.ActiveForm != "" {
		return t.ActiveForm
	}
	return "等待执行"
}

func (t TaskTodo) statusText() string {
	switch strings.ToLower(t.Status) {
	case "completed":
		return "已完成"
	case "in_progress", "inprogress":
		return "进行中"
	case "blocked":
		return "已阻塞"
	case "pending":
		return "待确认"
	default:
		if t.Status != "" {
			return t.Status
		}
		return "待确认"
	}
}

func parseWriteTodosArgs(raw string) ([]TaskTodo, bool) {
	var payload taskTodosPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return nil, false
	}
	if len(payload.Todos) == 0 {
		return nil, false
	}
	return payload.Todos, true
}

func parseUpdatedTodoListResult(raw string) ([]TaskTodo, bool) {
	const prefix = "Updated todo list to "
	if !strings.HasPrefix(raw, prefix) {
		return nil, false
	}

	var todos []TaskTodo
	if err := json.Unmarshal([]byte(strings.TrimPrefix(raw, prefix)), &todos); err != nil {
		return nil, false
	}
	if len(todos) == 0 {
		return nil, false
	}
	return todos, true
}

func cloneTodos(src []TaskTodo) []TaskTodo {
	if len(src) == 0 {
		return nil
	}
	dst := make([]TaskTodo, len(src))
	copy(dst, src)
	return dst
}

func cloneSkillNames(src []string) []string {
	if len(src) == 0 {
		return nil
	}
	dst := make([]string, len(src))
	copy(dst, src)
	return dst
}

func mergeSkillNames(existing, next []string) []string {
	seen := make(map[string]bool, len(existing)+len(next))
	merged := make([]string, 0, len(existing)+len(next))

	for _, name := range existing {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		merged = append(merged, name)
	}

	for _, name := range next {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		merged = append(merged, name)
	}

	if len(merged) == 0 {
		return nil
	}
	return merged
}

func columnComponent(id string, children []string) Component {
	return Component{
		ID: id,
		Component: ComponentValue{
			Column: &ColumnComp{
				Children: ChildrenValue{
					ExplicitList: children,
				},
			},
		},
	}
}

func cardComponent(id, child string) Component {
	return Component{
		ID: id,
		Component: ComponentValue{
			Card: &CardComp{Child: child},
		},
	}
}

func textLiteralComponent(id, value, usageHint string) Component {
	return Component{
		ID: id,
		Component: ComponentValue{
			Text: &TextComp{
				Text: StringValue{
					LiteralString: value,
				},
				UsageHint: usageHint,
			},
		},
	}
}

func textBoundComponent(id, path, usageHint string) Component {
	return Component{
		ID: id,
		Component: ComponentValue{
			Text: &TextComp{
				Text: StringValue{
					Path: path,
				},
				UsageHint: usageHint,
			},
		},
	}
}

func roleToLabel(role schema.RoleType) string {
	switch role {
	case schema.User:
		return "You"
	case schema.Assistant:
		return "Agent"
	case schema.Tool:
		return "Tool"
	case toolCallRole:
		return "tool call"
	case toolResultRole:
		return "tool result"
	case approvalNeededRole:
		return "approval needed"
	case schema.System:
		return "System"
	default:
		if role != "" {
			return string(role)
		}
		return "Agent"
	}
}

func uiMessage(role schema.RoleType, content string) *schema.Message {
	return &schema.Message{
		Role:    role,
		Content: content,
	}
}

func shouldKeepFullToolText(kind, text string) bool {
	if kind == "approval needed" {
		return true
	}
	if strings.Contains(text, "write_todos") {
		return true
	}
	if strings.HasPrefix(text, "Updated todo list to ") {
		return true
	}
	return false
}
