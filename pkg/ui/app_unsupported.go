//go:build !darwin && !linux && !windows

package ui

import (
	"fmt"
	"github.com/altenwald/backlog/pkg/store"
	"runtime"
)

type BacklogApp struct{}

func NewBacklogApp(store.Backend) *BacklogApp { return &BacklogApp{} }
func (*BacklogApp) Run() error {
	return fmt.Errorf("GoGPU desktop is not supported on %s; CLI and MCP are available", runtime.GOOS)
}
func RunPreview() { fmt.Println("GoGPU desktop preview is unsupported on this platform") }
