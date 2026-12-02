package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

// Phase represents the current UI phase
type Phase string

const (
	PhaseIdle    Phase = "idle"
	PhaseWorking Phase = "working"
)

// keyBinding pairs a key with what it does. The help screen and the controls
// list are both rendered from keyBindings, so they cannot drift apart.
type keyBinding struct {
	key   string
	label string
}

var keyBindings = []keyBinding{
	{"Space", "Toggle keep-awake"},
	{"s", "Setup passwordless mode"},
	{"h", "Open help"},
	{"esc", "Close help / Quit"},
	{"r", "Refresh"},
	{"q", "Quit"},
}

var helpText = buildHelpText()

func buildHelpText() string {
	var b strings.Builder
	b.WriteString(`NoSleep prevents your Mac from sleeping by toggling the system
disablesleep setting via pmset. This works with lid closed and on battery.

Key Bindings
`)
	for _, kb := range keyBindings {
		fmt.Fprintf(&b, "  %-8s%s\n", kb.key, kb.label)
	}
	b.WriteString(`
Safety
  Your Mac can remain awake with lid closed and while not on power.
  This can increase battery drain and cause the laptop to become hot,
  especially in a bag or poorly ventilated space. Use intentionally.

Note: First time users should press 's' to enable passwordless mode.`)
	return b.String()
}

type model struct {
	client       *Client
	sleepState   SleepState
	phase        Phase
	showHelp     bool
	errorMessage string
	errorSeq     int
	statusFailed bool
	spinner      spinner.Model
	width        int
	height       int
}

// Message types used by Bubble Tea to update application state
type (
	statusMsg     struct{ state SleepState }
	workDoneMsg   struct{}
	setupDoneMsg  struct{ err error }
	errorMsg      struct{ message string }
	clearErrorMsg struct{ seq int }
)

// Model initialization
func initialModel(client *Client) model {
	return model{
		client:       client,
		sleepState:   StateUnknown,
		phase:        PhaseIdle,
		showHelp:     false,
		errorMessage: "",
		spinner:      spinner.New(spinner.WithSpinner(spinner.Line)),
		width:        0,
		height:       0,
	}
}

// Model methods
func (m model) Init() tea.Cmd {
	return checkStatus(m.client)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		// Allow esc to close help or quit the app
		if msg.String() == "esc" {
			if m.showHelp {
				m.showHelp = false
				return m, nil
			}
			return m, tea.Quit
		}

		// Handle key presses when not in working phase
		if m.phase != PhaseWorking {
			switch msg.String() {
			case " ":
				// Toggle sleep state based on current state
				switch m.sleepState {
				case StateNormal:
					m.phase = PhaseWorking
					return m, tea.Batch(toggleSleep(m.client, true), m.spinner.Tick)
				case StateAwake:
					m.phase = PhaseWorking
					return m, tea.Batch(toggleSleep(m.client, false), m.spinner.Tick)
				default:
					// For unknown state or other cases, we can't toggle
					return m, nil
				}
			case "s":
				m.phase = PhaseWorking
				return m, tea.Batch(runSetup(m.client), m.spinner.Tick)
			case "h":
				// h opens help (only if not already open)
				if !m.showHelp {
					m.showHelp = true
				}
				return m, nil
			case "r":
				m.phase = PhaseWorking
				return m, tea.Batch(checkStatus(m.client), m.spinner.Tick)
			case "q", "ctrl+c":
				return m, tea.Quit
			}
		} else {
			// During working phase, only allow quitting
			switch msg.String() {
			case "q", "ctrl+c":
				return m, tea.Quit
			}
		}

	case statusMsg:
		m.sleepState = msg.state
		m.phase = PhaseIdle
		m.errorMessage = ""
		m.statusFailed = false
		return m, nil

	case workDoneMsg:
		m.phase = PhaseIdle
		m.errorMessage = ""
		return m, checkStatus(m.client)

	case setupDoneMsg:
		m.phase = PhaseIdle
		if msg.err != nil {
			return m.handleError(fmt.Sprintf("Setup failed: %v", msg.err))
		}
		m.errorMessage = ""
		return m, checkStatus(m.client)

	case errorMsg:
		m.phase = PhaseIdle
		return m.handleError(msg.message)

	case clearErrorMsg:
		// Ignore timers from superseded errors so they cannot clear a newer message early.
		if msg.seq == m.errorSeq {
			m.errorMessage = ""
		}
		return m, nil

	case spinner.TickMsg:
		// Only keep ticking while working; idle screens don't need redraws.
		if m.phase != PhaseWorking {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	}

	return m, nil
}

// Helper method for error handling
func (m model) handleError(message string) (tea.Model, tea.Cmd) {
	m.errorMessage = message
	m.statusFailed = true
	m.errorSeq++
	seq := m.errorSeq
	return m, tea.Tick(5*time.Second, func(_ time.Time) tea.Msg {
		return clearErrorMsg{seq: seq}
	})
}
