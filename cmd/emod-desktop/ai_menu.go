package main

import (
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/hpcsc/emod/internal/desktop"
)

// aiMenu hides its items in place and never rebuilds the menu, because on macOS
// a rebuild discards the items AppKit added to the menu at launch.
type aiMenu struct {
	items   []*application.MenuItem
	undo    *application.MenuItem
	running atomic.Bool
}

var _ desktop.AIMenu = (*aiMenu)(nil)

func newAIMenu(window *application.WebviewWindow) *aiMenu {
	showPanel := application.NewMenuItem("Show AI Panel").
		OnClick(func(*application.Context) {
			window.EmitEvent("ai:panel-requested")
		})

	reviewModel := application.NewMenuItem("Review Model").
		OnClick(func(*application.Context) {
			window.EmitEvent("ai:review-requested")
		})

	undo := application.NewMenuItem("Undo AI Change").SetEnabled(false).
		OnClick(func(*application.Context) {
			window.EmitEvent("ai:undo-requested")
		})

	return &aiMenu{items: []*application.MenuItem{showPanel, reviewModel, undo}, undo: undo}
}

func (m *aiMenu) menu() *application.Menu {
	return application.NewMenuFromItems(m.items[0], m.items[1:]...)
}

// started records that the app runs, which is when the main thread dispatch of
// the framework exists. Before that a change applies in place, while the menu is
// still built: nothing else can reach the items until the app runs.
func (m *aiMenu) started() {
	m.running.Store(true)
}

func (m *aiMenu) Show(configured bool) {
	if !m.running.Load() {
		m.apply(configured)
		return
	}
	application.InvokeAsync(func() { m.apply(configured) })
}

func (m *aiMenu) apply(configured bool) {
	for _, item := range m.items {
		item.SetHidden(!configured)
	}
}

func (m *aiMenu) SetUndoAvailable(available bool) {
	if !m.running.Load() {
		m.undo.SetEnabled(available)
		return
	}
	application.InvokeAsync(func() { m.undo.SetEnabled(available) })
}
