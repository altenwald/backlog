//go:build darwin || linux || windows

package ui

import (
	"fmt"
	"github.com/gogpu/ui/geometry"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
)

// A row may stretch its children; only paint a compact label beside its title.
type taskTierBadge struct {
	*p.BoxWidget
	label                  string
	background, foreground widget.Color
}

func (b *preview) taskTierBadge(tier int) widget.Widget {
	return &taskTierBadge{BoxWidget: p.Box().Width(38), label: fmt.Sprintf("T%d", tier), background: b.theme.Colors.AccentLight, foreground: b.theme.Colors.OnSurface}
}
func (w *taskTierBadge) Draw(_ widget.Context, c widget.Canvas) {
	r := w.Bounds()
	r.Max.Y = r.Min.Y + 22
	c.DrawRoundRect(r, w.background, 4)
	c.DrawText(w.label, geometry.NewRect(r.Min.X, r.Min.Y+2, r.Width(), 18), 12, w.foreground, false, widget.TextAlignCenter)
}
