package ui

import (
	"context"
	"testing"

	"fyne.io/fyne/v2/test"
	"github.com/altenwald/backlog/pkg/usage"
)

type countingUsageProvider struct{ calls int }

func (p *countingUsageProvider) Name() string { return "Claude" }
func (p *countingUsageProvider) Capture(context.Context) (usage.Quota, error) {
	p.calls++
	return usage.Quota{}, nil
}

func TestDisabledUsageProviderSkipsCapture(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	base := &countingUsageProvider{}
	p := configuredUsageProvider{Provider: base, prefs: a.Preferences()}
	ctx := context.Background()
	p.Capture(ctx)
	if base.calls != 1 {
		t.Fatal("provider should be enabled by default")
	}
	a.Preferences().SetBool(usagePreferenceKey("Claude"), false)
	if _, err := p.Capture(ctx); err != usage.ErrUnavailable || base.calls != 1 {
		t.Fatal("disabled provider captured quota")
	}
	a.Preferences().SetBool(usagePreferenceKey("Claude"), true)
	p.Capture(ctx)
	if base.calls != 2 {
		t.Fatal("provider did not resume after enabling")
	}
}
