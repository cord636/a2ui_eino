/*
 * Copyright 2025 CloudWeGo Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package tool

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/schema"
)

// FollowUpInfo is the information presented to the user during an interrupt.
type FollowUpInfo struct {
	Question        string
	Options         []string
	SelectedOptions []string
	CustomOption    string
	UserOption      string // Final answer for this round, populated by the user.
}

type BatchFollowUpQuestion struct {
	Question        string
	Options         []string
	SelectedOptions []string
	CustomOption    string
	UserOption      string
}

type BatchFollowUpInfo struct {
	Questions []BatchFollowUpQuestion
}

func (fi *FollowUpInfo) String() string {
	var sb strings.Builder
	sb.WriteString("BoBo 需要知道更多的信息才能更好为你服务。\n")
	if question := strings.TrimSpace(fi.Question); question != "" {
		sb.WriteString("问题：")
		sb.WriteString(question)
		sb.WriteString("\n")
	}
	if len(fi.Options) > 0 {
		sb.WriteString("可选答案：\n")
		for i, option := range fi.Options {
			option = strings.TrimSpace(option)
			if option == "" {
				continue
			}
			_, _ = fmt.Fprintf(&sb, "%d. %s\n", i+1, option)
		}
	}
	sb.WriteString("你也可以输入你自己的本次答案。")
	return sb.String()
}

// FollowUpState is the state saved during the interrupt.
type FollowUpState struct {
	Question string
	Options  []string
}

type BatchFollowUpState struct {
	Questions []BatchFollowUpQuestion
}

// FollowUpToolInput defines the input schema for our tool.
type FollowUpToolInput struct {
	Question       string                  `json:"question" jsonschema_description:"单个问题。需要向用户确认时使用，使用疑问句表达。"`
	Options        []string                `json:"options" jsonschema_description:"单个问题对应的候选答案列表。每个选项都必须是用户可以直接选择的中文陈述句，不要使用问句，不要编号。"`
	BatchQuestions []BatchFollowUpQuestion `json:"batchQuestions,omitempty" jsonschema_description:"当你需要同时向用户确认多个问题时使用。每一项都包含一个 question 和其对应的 options。前端会在一个面板里逐题展示并最终统一提交。"`
}

func init() {
	schema.Register[*FollowUpInfo]()
	schema.Register[*FollowUpState]()
	schema.Register[*BatchFollowUpInfo]()
	schema.Register[*BatchFollowUpState]()
	schema.Register[*BatchFollowUpQuestion]()
}

func FollowUp(ctx context.Context, input *FollowUpToolInput) (string, error) {
	batchQuestions := normalizeBatchFollowUpQuestions(input)
	if len(batchQuestions) > 1 {
		return followUpBatch(ctx, batchQuestions)
	}
	if len(batchQuestions) == 1 {
		input.Question = batchQuestions[0].Question
		input.Options = batchQuestions[0].Options
	}

	question := strings.TrimSpace(input.Question)
	options := normalizeFollowUpOptions(input.Options)

	wasInterrupted, _, storedState := tool.GetInterruptState[*FollowUpState](ctx)

	if !wasInterrupted {
		info := &FollowUpInfo{Question: question, Options: options}
		state := &FollowUpState{Question: question, Options: options}

		return "", tool.StatefulInterrupt(ctx, info, state)
	}

	isResumeTarget, hasData, resumeData := tool.GetResumeContext[*FollowUpInfo](ctx)

	if !isResumeTarget {
		info := &FollowUpInfo{Question: storedState.Question, Options: storedState.Options}
		return "", tool.StatefulInterrupt(ctx, info, storedState)
	}

	if !hasData {
		return "", fmt.Errorf("BoBo 在没有用户回答的情况下恢复了工具")
	}

	answer := strings.TrimSpace(resumeData.UserOption)
	if answer == "" {
		var parts []string
		for _, selected := range resumeData.SelectedOptions {
			selected = strings.TrimSpace(selected)
			if selected != "" {
				parts = append(parts, selected)
			}
		}
		if custom := strings.TrimSpace(resumeData.CustomOption); custom != "" {
			parts = append(parts, custom)
		}
		answer = strings.Join(parts, "\n")
	}

	if answer == "" {
		return "", fmt.Errorf("BoBo 在没有用户回答的情况下恢复了工具")
	}

	return answer, nil
}

func GetFollowUpTool() tool.InvokableTool {
	t, err := utils.InferTool(
		"FollowUpTool",
		"当 BoBo 缺少关键信息、无法安全继续、或需要用户明确偏好时使用此工具。单个问题时传入 question 和 options。多个问题都必须确认时，传入 batchQuestions。无论是 options 还是 batchQuestions 里的每个 options，都必须是可供用户直接选择的陈述句答案列表，而不是问句、编号或解释。前端会展示选项，并提供每题自己的本次答案输入框；如果是 batchQuestions，前端会在同一个面板中逐题切换并最终统一提交。",
		FollowUp,
	)
	if err != nil {
		log.Fatal(err)
	}
	return t
}

func normalizeFollowUpOptions(options []string) []string {
	result := make([]string, 0, len(options))
	for _, option := range options {
		option = strings.TrimSpace(option)
		if option == "" {
			continue
		}
		result = append(result, option)
	}
	return result
}

func normalizeBatchFollowUpQuestions(input *FollowUpToolInput) []BatchFollowUpQuestion {
	result := make([]BatchFollowUpQuestion, 0, len(input.BatchQuestions))
	for _, item := range input.BatchQuestions {
		question := strings.TrimSpace(item.Question)
		options := normalizeFollowUpOptions(item.Options)
		if question == "" {
			continue
		}
		result = append(result, BatchFollowUpQuestion{
			Question: question,
			Options:  options,
		})
	}
	return result
}

func followUpBatch(ctx context.Context, questions []BatchFollowUpQuestion) (string, error) {
	wasInterrupted, _, storedState := tool.GetInterruptState[*BatchFollowUpState](ctx)

	if !wasInterrupted {
		info := &BatchFollowUpInfo{Questions: questions}
		state := &BatchFollowUpState{Questions: questions}
		return "", tool.StatefulInterrupt(ctx, info, state)
	}

	isResumeTarget, hasData, resumeData := tool.GetResumeContext[*BatchFollowUpInfo](ctx)
	if !isResumeTarget {
		info := &BatchFollowUpInfo{Questions: storedState.Questions}
		return "", tool.StatefulInterrupt(ctx, info, storedState)
	}
	if !hasData {
		return "", fmt.Errorf("BoBo 在没有用户回答的情况下恢复了批量提问工具")
	}

	var answers []string
	for _, item := range resumeData.Questions {
		answer := strings.TrimSpace(item.UserOption)
		if answer == "" {
			var parts []string
			for _, selected := range item.SelectedOptions {
				selected = strings.TrimSpace(selected)
				if selected != "" {
					parts = append(parts, selected)
				}
			}
			if custom := strings.TrimSpace(item.CustomOption); custom != "" {
				parts = append(parts, custom)
			}
			answer = strings.Join(parts, "\n")
		}
		if answer == "" {
			return "", fmt.Errorf("BoBo 在没有用户回答的情况下恢复了批量提问工具")
		}
		answers = append(answers, fmt.Sprintf("问题：%s\n答案：%s", strings.TrimSpace(item.Question), answer))
	}

	return strings.Join(answers, "\n\n"), nil
}
