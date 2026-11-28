//go:build darwin || linux || windows

package ui

import (
	"reflect"
	"testing"
)

func TestTreeBranches(t *testing.T) {
	ids := []int{0, 1, 3, 2, 4}
	for _, tc := range []struct {
		id       int
		lines    []bool
		children bool
	}{
		{0, nil, true}, {1, []bool{true}, true}, {3, []bool{true, false}, false}, {2, []bool{false}, false}, {4, nil, false},
	} {
		got := treeBranchFor(tc.id, ids)
		if !reflect.DeepEqual(got.continues, tc.lines) || got.hasChildren != tc.children {
			t.Errorf("task %d: %+v", tc.id, got)
		}
	}
	for _, id := range []int{2, 3} {
		if got := treeBranchFor(id, []int{2, 3}); len(got.continues) != 0 {
			t.Errorf("hidden parents must not leave dangling lines: %+v", got)
		}
	}
}
