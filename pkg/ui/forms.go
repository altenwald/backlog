//go:build darwin || linux || windows

package ui

import (
	"fmt"
	"github.com/altenwald/backlog/pkg/model"
	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/core/textfield"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/theme/fluent"
	"github.com/gogpu/ui/widget"
	"strconv"
	"strings"
	"time"
)

type editField struct {
	label, value string
	multiline    bool
}
type editForm struct {
	title  string
	fields []editField
	save   func([]editField) error
	cancel func()
	error  string
}

func (b *preview) openForm(title string, fields []editField, save func([]editField) error) {
	b.about = false
	b.editor = &editForm{title: title, fields: fields, save: save}
	b.tab = "Task"
}
func (b *preview) confirm(title string, fn func() error) {
	b.openForm(title, nil, func([]editField) error { return fn() })
}
func (b *preview) formView() widget.Widget {
	f := b.editor
	rows := []widget.Widget{b.text(f.title, 18).Bold()}
	for i, field := range f.fields {
		var input widget.Widget
		if field.multiline {
			input = newMultiline(field.value, b.theme, func(value string) { f.fields[i].value = value })
		} else {
			input = newTextField(textfield.InitialValue(field.value), textfield.OnChange(func(value string) { f.fields[i].value = value }), textfield.PainterOpt(fluent.TextFieldPainter{Theme: b.theme}))
		}
		rows = append(rows, b.text(field.label, 13).Bold(), input)
	}
	if f.error != "" {
		rows = append(rows, b.paragraph(f.error))
	}
	rows = append(rows, p.HBox(b.action("Save / Confirm", true, func() {
		if err := f.save(f.fields); err != nil {
			f.error = err.Error()
			return
		}
		if b.editor == f {
			b.editor = nil
		}
		b.refreshData()
	}), b.action("Cancel", false, func() {
		if f.cancel != nil {
			f.cancel()
		}
		b.editor = nil
	})).Gap(8))
	return scrollview.New(p.VBox(rows...).Gap(10).Padding(14), scrollview.ScrollStep(verticalScrollStep))
}
func (b *preview) editProject(create bool) {
	if b.store == nil {
		b.status = "Project editing is available in the main app."
		return
	}
	slug, name, description := "", "", ""
	if !create {
		project, err := b.store.GetProject(b.activeSlug)
		if !b.report(err) || project == nil {
			return
		}
		slug, name, description = project.Slug, project.Name, project.Description
	}
	original := slug
	b.openForm("Project", []editField{{"Slug", slug, false}, {"Name", name, false}, {"Description", description, true}}, func(f []editField) error {
		if strings.TrimSpace(f[0].value) == "" || strings.TrimSpace(f[1].value) == "" {
			return fmt.Errorf("Slug and name are required")
		}
		var project *model.Project
		var err error
		if create {
			project, err = b.store.CreateProject(f[0].value, f[1].value, f[2].value)
		} else {
			project, err = b.store.UpdateProject(original, model.ProjectUpdate{NewSlug: &f[0].value, Name: &f[1].value, Description: &f[2].value})
		}
		if err != nil {
			return err
		}
		return b.store.SetActiveProject(project.Slug)
	})
}
func (b *preview) editTask(create bool) {
	if b.store == nil {
		b.status = "Task editing is available in the main app."
		return
	}
	if b.activeSlug == "" {
		b.status = "Create or select a project first."
		return
	}
	t := model.Task{Size: model.SizeM, Tier: model.Tier2}
	if !create {
		var ok bool
		t, ok = b.selectedTask()
		if !ok {
			return
		}
	}
	due := ""
	if t.DueAt != nil {
		due = t.DueAt.Local().Format("2006-01-02 15:04")
	}
	slug := b.activeSlug
	b.openForm("Task", []editField{{"Title", t.Title, false}, {"Description", t.Description, true}, {"Size (XS, S, M, L, XL)", string(t.Size), false}, {"Priority (1–5)", strconv.Itoa(int(t.Tier)), false}, {"Assignee", t.Assignee, false}, {"Dependencies (IDs separated by commas)", strings.Join(t.DependsOn, ", "), false}, {"Due date (YYYY-MM-DD HH:MM)", due, false}, {"Resolution", t.Resolution, true}}, func(f []editField) error {
		title := strings.TrimSpace(f[0].value)
		if title == "" {
			return fmt.Errorf("Title is required")
		}
		size := model.Size(strings.ToUpper(strings.TrimSpace(f[2].value)))
		switch size {
		case model.SizeXS, model.SizeS, model.SizeM, model.SizeL, model.SizeXL:
		default:
			return fmt.Errorf("Choose XS, S, M, L or XL")
		}
		tier, err := strconv.Atoi(f[3].value)
		if err != nil || tier < 1 || tier > 5 {
			return fmt.Errorf("Priority must be between 1 and 5")
		}
		var date *time.Time
		if f[6].value != "" {
			v, err := time.ParseInLocation("2006-01-02 15:04", f[6].value, time.Local)
			if err != nil {
				return fmt.Errorf("Use YYYY-MM-DD HH:MM for the due date")
			}
			date = &v
		}
		deps := []string{}
		for _, id := range strings.Split(f[5].value, ",") {
			if id = strings.TrimSpace(id); id != "" {
				deps = append(deps, id)
			}
		}
		if create {
			added, err := b.store.AddTask(slug, model.Task{Title: title, Description: f[1].value, Size: size, Tier: model.Tier(tier), Assignee: f[4].value, DependsOn: deps, DueAt: date, Resolution: f[7].value})
			if err == nil {
				b.selectedID = added.ID
			}
			return err
		}
		_, err = b.store.UpdateTask(slug, model.TaskUpdate{ID: t.ID, ExpectedUpdatedAt: &t.UpdatedAt, Title: title, Description: &f[1].value, Size: size, Tier: model.Tier(tier), DependsOn: deps, DueAt: date, ClearDueAt: date == nil, Resolution: f[7].value})
		if err == nil && f[4].value != t.Assignee {
			_, err = b.store.AssignTask(slug, t.ID, f[4].value)
		}
		return err
	})
}
