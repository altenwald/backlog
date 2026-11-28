//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/core/tabview"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/theme/fluent"
	"github.com/gogpu/ui/widget"
)

// Folder-style tabs join the active page at the bottom; there is no outer
// focus rectangle. Keyboard focus and navigation remain managed by tabview.
type folderTabPainter struct{ fluent.TabViewPainter }

func (p folderTabPainter) PaintTabBar(c widget.Canvas, s tabview.PaintState) {
	cs := p.Theme.Colors
	c.DrawRect(s.Bounds, cs.SurfaceSecondary)
	baseline := s.Bounds.Max.Y - 1
	for _, tab := range s.Tabs {
		if !tab.Selected {
			c.DrawLine(geometry.Pt(tab.Bounds.Min.X, baseline), geometry.Pt(tab.Bounds.Max.X, baseline), cs.StrokeDefault, 1)
		}
	}
	for _, tab := range s.Tabs {
		r := tab.Bounds
		r.Min.X += 3
		r.Max.X -= 3
		r.Min.Y += 7
		r.Max.Y = baseline
		bg, fg := cs.SurfaceSecondary, cs.OnSurfaceSecond
		if tab.Selected {
			bg = cs.Surface
			fg = cs.OnSurface
		} else if tab.Hovered {
			bg = cs.FillSecond
			fg = cs.OnSurface
		}
		// Round the top corners; square the bottom to connect to the content.
		c.DrawRoundRect(r, bg, 7)
		c.DrawRect(geometry.NewRect(r.Min.X, r.Max.Y-8, r.Width(), 9), bg)
		if tab.Selected {
			c.DrawLine(geometry.Pt(r.Min.X+7, r.Min.Y), geometry.Pt(r.Max.X-7, r.Min.Y), cs.StrokeDefault, 1)
			c.DrawLine(geometry.Pt(r.Min.X, r.Min.Y+7), geometry.Pt(r.Min.X+7, r.Min.Y), cs.StrokeDefault, 1)
			c.DrawLine(geometry.Pt(r.Max.X-7, r.Min.Y), geometry.Pt(r.Max.X, r.Min.Y+7), cs.StrokeDefault, 1)
			c.DrawLine(geometry.Pt(r.Min.X, r.Min.Y+7), geometry.Pt(r.Min.X, r.Max.Y), cs.StrokeDefault, 1)
			c.DrawLine(geometry.Pt(r.Max.X, r.Min.Y+7), geometry.Pt(r.Max.X, r.Max.Y), cs.StrokeDefault, 1)
			c.DrawRect(geometry.NewRect(r.Min.X+1, r.Max.Y-8, r.Width()-2, 10), bg)
			c.DrawLine(geometry.Pt(r.Min.X, r.Max.Y-8), geometry.Pt(r.Min.X, r.Max.Y+1), cs.StrokeDefault, 1)
			c.DrawLine(geometry.Pt(r.Max.X, r.Max.Y-8), geometry.Pt(r.Max.X, r.Max.Y+1), cs.StrokeDefault, 1)
		}
		label := geometry.NewRect(r.Min.X, r.Min.Y+9, r.Width(), 22)
		c.DrawText(tab.Label, label, 14, fg, tab.Selected, widget.TextAlignCenter)
	}
}
