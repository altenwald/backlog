package ui

import (
	"context"
	"strings"

	"fyne.io/fyne/v2"
	"github.com/altenwald/backlog/pkg/usage"
)

func usagePreferenceKey(name string) string {
	return "usage.enabled." + strings.ToLower(name)
}

func usageEnabled(prefs fyne.Preferences, name string) bool {
	return prefs.BoolWithFallback(usagePreferenceKey(name), true)
}

// Preferences belong to this machine, not to a shared project.
type configuredUsageProvider struct {
	usage.Provider
	prefs fyne.Preferences
}

func (p configuredUsageProvider) Capture(ctx context.Context) (usage.Quota, error) {
	if !usageEnabled(p.prefs, p.Name()) {
		return usage.Quota{}, usage.ErrUnavailable
	}
	return p.Provider.Capture(ctx)
}

func configuredUsageProviders(prefs fyne.Preferences) []usage.Provider {
	providers := usage.DefaultProviders()
	for i, p := range providers {
		providers[i] = configuredUsageProvider{Provider: p, prefs: prefs}
	}
	return providers
}
