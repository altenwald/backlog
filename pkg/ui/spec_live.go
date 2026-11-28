//go:build darwin || linux || windows

package ui

import (
	"fmt"
	"github.com/altenwald/backlog/pkg/model"
	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/core/splitview"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
)

func (b *preview) liveSpecification() widget.Widget {
	pages := []widget.Widget{}
	for i, s := range b.sections {
		pages = append(pages, b.pageButton(s.Title, i))
	}
	pageList := b.pageList(pages, b.action("New page", false, func() { b.editSpec(true) }))
	var content widget.Widget = b.text("Create a specification page to get started.", 14)
	if len(b.sections) > 0 {
		content = b.specDocument()
	}
	buttons := p.HBox(b.action("Edit", false, func() { b.editSpec(false) }), b.action("Delete page", false, b.deleteSpec)).Gap(6)
	right := p.VBox(buttons, b.rule(), p.Expanded(scrollview.New(content, scrollview.ScrollStep(verticalScrollStep)))).Gap(12).Padding(12)
	return newDividerSplit(splitview.First(pageList), splitview.Second(right), splitview.InitialRatio(b.specRatio), splitview.MinFirst(150), splitview.MinSecond(300), splitview.OnRatioChange(func(r float32) { b.specRatio = r }))
}
func (b *preview) editSpec(create bool) {
	if b.activeSlug == "" {
		b.status = "Select a project first."
		return
	}
	section := model.SpecSection{}
	if !create {
		if b.page >= len(b.sections) {
			return
		}
		section = b.sections[b.page]
	}
	slug := b.activeSlug
	b.openForm("Specification page", []editField{{"Page ID", section.ID, false}, {"Title", section.Title, false}, {"Markdown", section.Body, true}}, func(f []editField) error {
		if f[0].value == "" || f[1].value == "" {
			return fmt.Errorf("Page ID and title are required")
		}
		var err error
		if create {
			_, err = b.store.AddSpecSection(slug, f[0].value, f[1].value, f[2].value, len(b.sections))
		} else {
			if f[0].value != section.ID {
				return fmt.Errorf("An existing page ID cannot be changed")
			}
			_, err = b.store.UpdateSpecSection(slug, section.ID, &f[1].value, &f[2].value, section.UpdatedAt)
		}
		if err == nil {
			b.tab = "Specification"
		}
		return err
	})
}
func (b *preview) deleteSpec() {
	if b.page >= len(b.sections) {
		return
	}
	s := b.sections[b.page]
	slug := b.activeSlug
	b.confirm("Delete page "+s.Title+"?", func() error {
		err := b.store.DeleteSpecSection(slug, s.ID, s.UpdatedAt)
		if err == nil {
			b.tab = "Specification"
		}
		return err
	})
}
