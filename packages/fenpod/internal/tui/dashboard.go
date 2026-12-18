package tui

import (
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/automate"
)

// KeyMsg is the subset of Bubble Tea key events the dashboard handles.
// Charm bubbletea stays optional until CI Go is 1.23+ (bubbletea 1.2+ pulls go 1.23).
type KeyMsg struct {
	Rune  rune
	CtrlC bool
	Esc   bool
}

type WindowSizeMsg struct {
	Width int
}

// Dashboard is the step-dashboard model (Init/Update/View, Charm-compatible later).
type Dashboard struct {
	Title    string
	Steps    []automate.Step
	Failure  string
	Width    int
	Quitting bool
}

func (m Dashboard) Init() {}

func (m Dashboard) Update(msg any) Dashboard {
	switch msg := msg.(type) {
	case KeyMsg:
		if msg.CtrlC || msg.Esc || msg.Rune == 'q' {
			m.Quitting = true
		}
	case WindowSizeMsg:
		m.Width = msg.Width
	}
	return m
}

func (m Dashboard) View() string {
	body := RenderSteps(m.Title, m.Steps)
	if strings.TrimSpace(m.Failure) != "" {
		body += "\n\n" + m.Failure
	}
	return body + "\n"
}
