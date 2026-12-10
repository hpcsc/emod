package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/hpcsc/emod/internal/desktop"
)

type aiProgressEvents struct {
	window *application.WebviewWindow
}

var _ desktop.AIProgressListener = (*aiProgressEvents)(nil)

func (e *aiProgressEvents) AttemptEnded(report string) {
	e.window.EmitEvent("ai:progress", report)
}
