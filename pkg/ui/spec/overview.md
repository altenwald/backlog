# 🚀 Backlog desktop
**Specification · draft 0.2**
A focused workspace for projects, dependencies and delivery. *Keep the familiar organization while improving readability.*

## 📊 Delivery matrix
Scroll horizontally inside this table to see the dependencies, dates and acceptance criteria.

| Task | Owner | Priority | Effort | Status | Dependency | Due date | Acceptance criteria |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Native interface | manuel | T1 | M | In progress | None | 2026-12-02 | Preserve project organization |
| Build without CGo | codex | T1 | L | In review | Native interface | 2026-12-04 | Build with CGO_ENABLED=0 |
| Project store | unassigned | T2 | L | Planned | Build without CGo | 2026-12-08 | Save and reload tasks |
| Keyboard navigation | unassigned | T3 | S | Overdue | None | 2026-11-26 | Reach all primary controls |

The surrounding text remains within the reading pane while the table moves independently.

## 🎯 Goals
- **Clarity:** show priority, effort, owner and due date together.
- **Continuity:** preserve the existing project and task hierarchy.
- **Speed:** navigate tasks and history with mouse or keyboard.

## 📋 Workflow at a glance
| Stage | Action | Result |
| --- | --- | --- |
| Plan | Write the specification | Shared scope |
| Organize | Set tiers and dependencies | Ordered task tree |
| Execute | Select and complete tasks | Updated progress |
| Review | Inspect timeline points | Historical context |

## ✨ Reading and editing
Use **bold for decisions**, *italics for nuance* and `inline code` for identifiers. A specification can mix paragraphs, lists and tables.
> A task should explain the intended result and how to verify it.

## ✅ Acceptance checklist
- [x] Task, Progress and Specification are distinct tabs.
- [x] The task tree keeps prerequisites visible.
- [x] Overdue tasks show an icon and a date.
- [ ] Connect project persistence and specification editing.

## 🧭 Example journey
1. Choose a project in the top toolbar.
2. Read its specification and identify the next dependency.
3. Select a task, review its due date and complete the work.
4. Open Progress and inspect a date on the X axis.

## Delivery notes
**Preview data only.** Dates, names and completion states in this experiment are examples. Editing and storage integration remain pending.
