//go:build darwin || linux || windows

package ui

import (
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/theme/fluent"
	"github.com/gogpu/ui/widget"
)

// Compact metadata chips, visually distinct from the action toolbar.
type metadataTag struct {
	*p.BoxWidget
	label string
	theme *fluent.Theme
}

func (w *metadataTag) Draw(_ widget.Context, c widget.Canvas) {
	r := w.Bounds()
	cs := w.theme.Colors
	c.DrawRoundRect(r, cs.OnSurface.WithAlpha(.06), r.Height()/2)
	c.StrokeRoundRect(r, cs.OnSurface.WithAlpha(.16), r.Height()/2, 1)
	c.DrawText(w.label, r, 12, cs.OnSurface, false, widget.TextAlignCenter)
}
