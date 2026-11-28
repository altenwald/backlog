//go:build darwin || linux || windows

package ui

import (
	"reflect"
	"testing"
)

func TestVisibleHierarchyAndFilters(t *testing.T) {
	b := &preview{tasks: []task{
		{title: "root", size: "L", tier: 1},
		{title: "child", size: "M", tier: 2},
		{title: "sibling", size: "S", tier: 2},
		{title: "grandchild", size: "S", tier: 3},
		{title: "independent", size: "S", tier: 3, done: true},
	}}
	if got := b.visible(); !reflect.DeepEqual(got, []int{0, 1, 3, 2, 4}) {
		t.Fatalf("tree order: %v", got)
	}
	b.size = "S"
	if got := b.visible(); !reflect.DeepEqual(got, []int{2, 3, 4}) {
		t.Fatalf("hidden parents must retain matching children: %v", got)
	}
	b.hideDone = true
	if got := b.visible(); !reflect.DeepEqual(got, []int{2, 3}) {
		t.Fatalf("hide completed: %v", got)
	}
	b.query = "grand"
	b.tier = 3
	if got := b.visible(); !reflect.DeepEqual(got, []int{3}) {
		t.Fatalf("combined filters: %v", got)
	}
}
