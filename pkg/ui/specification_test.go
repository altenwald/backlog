//go:build darwin || linux || windows

package ui

import (
	"runtime"
	"testing"
)

func TestSpecificationRendersLongDocuments(t *testing.T) {
	data, err := specificationFiles.ReadFile("spec/overview.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		img := renderSpecification(string(data), 400, dark)
		if img.Bounds().Dy() < 700 {
			t.Fatalf("document unexpectedly short: %v", img.Bounds())
		}
	}
}
func TestSpecificationEmojiOnMac(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("system emoji font is macOS-specific")
	}
	if specEmoji('🚀', 24) == nil {
		t.Fatal("emoji font did not render rocket")
	}
}
