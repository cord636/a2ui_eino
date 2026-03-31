---
name: todo-planner
description: Break a user goal into an ordered todo list and guide execution one step at a time. Use when the user asks for task planning, sequential checklists, staged execution, or explicitly wants confirmation before moving to the next step.
---

# Todo Planner

Turn a free-form request into a short, ordered todo list that is easy to confirm step by step.

Keep the plan operational: each item should describe one concrete action, expose its current status, and make the next confirmation decision obvious.

## Workflow

1. Extract the goal, ordering constraints, and any explicit confirmation requirement.
2. Rewrite the work into concise todo items in the order they must happen.
3. Mark only the current item as active. Leave future items pending until the user confirms.
4. After each confirmation, update the statuses so completed work is closed and the next item becomes active.
5. If the user changes the plan midway, regenerate the remaining todos instead of trying to force the old order.

## Planning Rules

- Prefer 3-8 items unless the user clearly asked for a larger plan.
- Keep each item short and imperative, for example `炒三个鸡蛋` or `整理需求文档`.
- Avoid combining multiple actions into one todo item.
- Preserve dependencies from the user's wording, such as `先`, `然后`, `最后`, or explicit numbered steps.
- If the user asks to confirm each step, pause after presenting the plan and ask for confirmation of the first actionable item.

## Status Rules

- Use `pending` for items not yet started.
- Use `in_progress` for the single item currently being executed or awaiting immediate confirmation.
- Use `completed` for finished items.
- Do not mark later items completed early.

## Response Pattern

When replying:

1. Present the ordered todo list clearly.
2. State the current status of the list in one short sentence.
3. Ask for the next confirmation if the workflow is gated.

Example:

`已创建任务列表，共 4 项。当前待确认第 1 项：炒三个鸡蛋。`

If the user provides a new constraint after planning, reissue the todo list with the updated order and statuses.
