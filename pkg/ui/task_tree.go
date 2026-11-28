//go:build darwin || linux || windows

package ui

import (
	"github.com/gogpu/ui/geometry"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
)

// Each level records whether its branch has a later visible sibling.
// Hidden prerequisites become roots, matching the filtered task outline.
type treeBranch struct {
	continues   []bool
	hasChildren bool
}

func treeBranchFor(id int, visible []int) treeBranch {
	return treeBranchForParent(id, visible, parentOf)
}
func treeBranchForParent(id int, visible []int, parentOf func(int) int) treeBranch {
	present := map[int]bool{}
	for _, i := range visible {
		present[i] = true
	}
	path := []int{id}
	for parent := parentOf(id); parent >= 0 && present[parent]; parent = parentOf(parent) {
		path = append([]int{parent}, path...)
	}
	b := treeBranch{}
	for _, node := range path[1:] {
		later := false
		seen := false
		for _, other := range visible {
			if other == node {
				seen = true
				continue
			}
			if seen && parentOf(other) == parentOf(node) {
				later = true
				break
			}
		}
		b.continues = append(b.continues, later)
	}
	for _, other := range visible {
		if parentOf(other) == id {
			b.hasChildren = true
			break
		}
	}
	return b
}

type treeGutter struct {
	*p.BoxWidget
	branch treeBranch
	color  widget.Color
}

func newTreeGutter(branch treeBranch, color widget.Color) *treeGutter {
	return &treeGutter{BoxWidget: p.Box().Width(float32(len(branch.continues))*24 - 6).Height(50), branch: branch, color: color}
}
func (w *treeGutter) Draw(_ widget.Context, c widget.Canvas) {
	r := w.Bounds()
	mid := r.Min.Y + r.Height()/2 - taskCheckLift
	for level, continues := range w.branch.continues {
		x := r.Min.X + 10 + float32(level)*24
		if level == len(w.branch.continues)-1 {
			end := mid
			if continues {
				end = r.Max.Y + 8
			}
			c.DrawLine(geometry.Pt(x, r.Min.Y-8), geometry.Pt(x, end), w.color, 1)
			c.DrawLine(geometry.Pt(x, mid), geometry.Pt(r.Max.X, mid), w.color, 1)
		} else if continues {
			c.DrawLine(geometry.Pt(x, r.Min.Y-8), geometry.Pt(x, r.Max.Y+8), w.color, 1)
		}
	}
}

type treeTaskRow struct {
	*p.BoxWidget
	branch treeBranch
	color  widget.Color
}

func (w *treeTaskRow) Draw(ctx widget.Context, c widget.Canvas) {
	w.BoxWidget.Draw(ctx, c)
	// Continue below the parent's checkbox into the children's gutter.
	if w.branch.hasChildren {
		r := w.Bounds()
		x := r.Min.X + 16 + float32(len(w.branch.continues))*24
		c.DrawLine(geometry.Pt(x, r.Min.Y+r.Height()/2+11-taskCheckLift), geometry.Pt(x, r.Max.Y), w.color, 1)
	}
}
