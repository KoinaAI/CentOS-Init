// SPDX-License-Identifier: AGPL-3.0-only
package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	lip "charm.land/lipgloss/v2"
	"github.com/KoinaAI/CentOS-Init/internal/engine"
)

func press(m *model, code rune) { m.Update(tea.KeyPressMsg{Code: code}) }

func TestReviewAndDryRun(t *testing.T) {
	m := newModel("test", true)
	press(m, tea.KeySpace)
	press(m, tea.KeyEnter)
	if m.stage != review || m.confirm || len(m.plan) != 4 {
		t.Fatal("review must require explicit selection")
	}
	press(m, tea.KeyEnter)
	if m.stage != choose {
		t.Fatal("default must return to task list")
	}
	press(m, tea.KeyEnter)
	press(m, tea.KeyRight)
	press(m, tea.KeyEnter)
	if m.stage != running {
		t.Fatal("expected dry run")
	}
	for range m.plan {
		m.Update(m.runNext()())
	}
	if m.stage != result || m.current != len(m.plan) || m.session != nil || m.failure != nil {
		t.Fatal("dry run did not complete cleanly")
	}
}

func TestSmallTerminalAndArchitecture(t *testing.T) {
	m := newModel("test", true)
	m.tasks = engine.Tasks("s390x")
	for i := range m.tasks {
		m.tasks[i].Selected = false
		if m.tasks[i].ID == "docker" {
			m.cursor = i
		}
	}
	press(m, tea.KeySpace)
	press(m, tea.KeyEnter)
	if m.stage != choose || m.selectedCount() != 0 {
		t.Fatal("unavailable task entered plan")
	}
	for _, size := range []tea.WindowSizeMsg{{Width: 40, Height: 15}, {Width: 80, Height: 24}, {Width: 120, Height: 32}} {
		m.Update(size)
		for range m.tasks {
			view := m.View().Content
			if lip.Height(view) > size.Height || lip.Width(view) > size.Width || !strings.Contains(view, "▸") {
				t.Fatalf("menu does not fit %v", size)
			}
			press(m, tea.KeyDown)
		}
	}
}
