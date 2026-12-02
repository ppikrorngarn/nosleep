package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

// updateKey sends a key press to the model. Returned commands are never
// executed by these tests, so no script or sudo call can happen.
func updateKey(m model, key string) (model, tea.Cmd) {
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
	return next.(model), cmd
}

// TestUpdate_DispatchEntersWorking checks that Space, r and s enter the
// working phase so the spinner card is shown and duplicate dispatches
// are blocked while a command runs.
func TestUpdate_DispatchEntersWorking(t *testing.T) {
	cases := []struct {
		name  string
		state SleepState
		key   string
	}{
		{"space-toggle-on", StateNormal, " "},
		{"space-toggle-off", StateAwake, " "},
		{"refresh", StateNormal, "r"},
		{"setup", StateNormal, "s"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := testModel(tc.state, 0, 0)
			m.client = &Client{}

			next, cmd := updateKey(m, tc.key)
			if next.phase != PhaseWorking {
				t.Errorf("expected phase %q after %q, got %q", PhaseWorking, tc.key, next.phase)
			}
			if cmd == nil {
				t.Errorf("expected a command to be dispatched for %q", tc.key)
			}
		})
	}
}

// TestUpdate_SpaceUnknownStateStaysIdle checks that Space with an unknown
// sleep state dispatches nothing and stays idle.
func TestUpdate_SpaceUnknownStateStaysIdle(t *testing.T) {
	m := testModel(StateUnknown, 0, 0)
	next, cmd := updateKey(m, " ")
	if next.phase != PhaseIdle || cmd != nil {
		t.Errorf("expected idle phase and no command, got phase=%q cmd=%v", next.phase, cmd)
	}
}

// TestUpdate_WorkingBlocksNewCommands checks that a second Space (or r/s/h)
// while working cannot start another command.
func TestUpdate_WorkingBlocksNewCommands(t *testing.T) {
	for _, key := range []string{" ", "r", "s", "h"} {
		m := testModel(StateNormal, 0, 0)
		m.phase = PhaseWorking

		next, cmd := updateKey(m, key)
		if cmd != nil {
			t.Errorf("key %q while working: expected no command, got one", key)
		}
		if next.phase != PhaseWorking {
			t.Errorf("key %q while working: expected phase to stay working, got %q", key, next.phase)
		}
		if next.showHelp {
			t.Errorf("key %q while working: help must not open", key)
		}
	}
}

// TestUpdate_QuitAllowedWhileWorking checks that q and ctrl+c still quit
// during the working phase.
func TestUpdate_QuitAllowedWhileWorking(t *testing.T) {
	keys := []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune("q")},
		{Type: tea.KeyCtrlC},
	}

	for _, key := range keys {
		m := testModel(StateNormal, 0, 0)
		m.phase = PhaseWorking

		_, cmd := m.Update(key)
		if cmd == nil {
			t.Fatalf("key %q while working: expected quit command", key)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("key %q while working: expected tea.QuitMsg", key)
		}
	}
}

// TestUpdate_ResultMessagesResetIdle checks that every command result
// message returns the model to the idle phase.
func TestUpdate_ResultMessagesResetIdle(t *testing.T) {
	msgs := []tea.Msg{
		statusMsg{state: StateAwake},
		workDoneMsg{},
		setupDoneMsg{err: nil},
		errorMsg{message: "boom"},
	}

	for _, msg := range msgs {
		m := testModel(StateNormal, 0, 0)
		m.phase = PhaseWorking

		next, _ := m.Update(msg)
		if next.(model).phase != PhaseIdle {
			t.Errorf("%T: expected phase to reset to idle, got %q", msg, next.(model).phase)
		}
	}
}

// TestUpdate_SpinnerTickOnlyWhileWorking checks that spinner ticks keep
// ticking only during the working phase, so idle screens don't redraw.
func TestUpdate_SpinnerTickOnlyWhileWorking(t *testing.T) {
	m := testModel(StateNormal, 0, 0)
	tick := m.spinner.Tick().(spinner.TickMsg)

	if _, cmd := m.Update(tick); cmd != nil {
		t.Error("expected no tick command while idle")
	}

	m.phase = PhaseWorking
	if _, cmd := m.Update(tick); cmd == nil {
		t.Error("expected a tick command while working")
	}
}

// TestUpdate_HelpDrivenByShowHelp checks that help opens with h and closes
// with esc without touching the phase.
func TestUpdate_HelpDrivenByShowHelp(t *testing.T) {
	m := testModel(StateNormal, 0, 0)

	next, _ := updateKey(m, "h")
	if !next.showHelp || next.phase != PhaseIdle {
		t.Errorf("expected help open and idle phase, got showHelp=%v phase=%q", next.showHelp, next.phase)
	}

	updated, cmd := next.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(model)
	if m.showHelp || cmd != nil {
		t.Errorf("expected esc to close help without quitting, got showHelp=%v cmd=%v", m.showHelp, cmd)
	}
}

// TestClearErrorMsg_StaleTimerIgnored checks that a clear timer from an older
// error does not wipe out a newer error message.
func TestClearErrorMsg_StaleTimerIgnored(t *testing.T) {
	m := initialModel(nil)
	next, _ := m.handleError("first error")
	next, _ = next.(model).handleError("second error")
	m = next.(model)

	stale := clearErrorMsg{seq: m.errorSeq - 1}
	next, _ = m.Update(stale)
	if got := next.(model).errorMessage; got != "second error" {
		t.Errorf("stale timer changed error message to %q, want %q", got, "second error")
	}
}

// TestClearErrorMsg_CurrentTimerClears checks that the timer belonging to the
// latest error still clears it.
func TestClearErrorMsg_CurrentTimerClears(t *testing.T) {
	m := initialModel(nil)
	next, _ := m.handleError("some error")
	m = next.(model)

	next, _ = m.Update(clearErrorMsg{seq: m.errorSeq})
	if got := next.(model).errorMessage; got != "" {
		t.Errorf("current timer left error message %q, want empty", got)
	}
}

// TestKeyBindings_SharedByHelpAndControls checks that every binding in the
// shared slice appears in both the help text and the controls list.
func TestKeyBindings_SharedByHelpAndControls(t *testing.T) {
	controls := createControls(testModel(StateNormal, 0, 0))
	for _, kb := range keyBindings {
		if !strings.Contains(helpText, kb.key) || !strings.Contains(helpText, kb.label) {
			t.Errorf("help text missing binding %q / %q", kb.key, kb.label)
		}
		if !strings.Contains(controls, kb.key) || !strings.Contains(controls, kb.label) {
			t.Errorf("controls list missing binding %q / %q", kb.key, kb.label)
		}
	}
}
