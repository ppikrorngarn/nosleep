package main

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// updateTestModel returns a model wired to a stand-in script that always
// prints the given output, so Update() can be exercised without nosleep.sh.
func updateTestModel(state SleepState, out string) model {
	m := initialModel(testClient("cat <<'OUT'\n" + out + "\nOUT\n"))
	m.sleepState = state
	return m
}

// runBatch runs cmd and returns the messages it produces, flattening a
// tea.Batch into its individual results.
func runBatch(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var msgs []tea.Msg
	for _, c := range batch {
		msgs = append(msgs, runBatch(c)...)
	}
	return msgs
}

func keyMsg(key string) tea.KeyMsg {
	switch key {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	}
}

// isQuit reports whether cmd is the tea.Quit command.
func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestUpdate_StatusMsg(t *testing.T) {
	m := updateTestModel(StateUnknown, "")
	m.phase = PhaseWorking
	m.errorMessage = "stale error"

	got, cmd := m.Update(statusMsg{state: StateAwake})
	m = got.(model)
	if m.sleepState != StateAwake || m.phase != PhaseIdle || m.errorMessage != "" {
		t.Errorf("statusMsg: got state=%q phase=%q error=%q, want awake/idle/empty", m.sleepState, m.phase, m.errorMessage)
	}
	if cmd != nil {
		t.Error("statusMsg: expected no follow-up command")
	}
}

func TestUpdate_WorkDoneMsgRefreshesStatus(t *testing.T) {
	m := updateTestModel(StateNormal, `{"ok":true,"state":"awake","disablesleep":1}`)
	m.phase = PhaseWorking
	m.errorMessage = "stale error"

	got, cmd := m.Update(workDoneMsg{})
	m = got.(model)
	if m.phase != PhaseIdle || m.errorMessage != "" {
		t.Errorf("workDoneMsg: got phase=%q error=%q, want idle/empty", m.phase, m.errorMessage)
	}
	if cmd == nil {
		t.Fatal("workDoneMsg: expected a status refresh command")
	}
	msg, ok := cmd().(statusMsg)
	if !ok || msg.state != StateAwake {
		t.Errorf("workDoneMsg: refresh produced %#v, want statusMsg{StateAwake}", msg)
	}
}

func TestUpdate_SetupDoneMsg(t *testing.T) {
	t.Run("success refreshes status", func(t *testing.T) {
		m := updateTestModel(StateUnknown, `{"ok":true,"state":"normal","disablesleep":0}`)
		m.phase = PhaseWorking

		got, cmd := m.Update(setupDoneMsg{err: nil})
		m = got.(model)
		if m.phase != PhaseIdle || m.errorMessage != "" {
			t.Errorf("setupDoneMsg: got phase=%q error=%q, want idle/empty", m.phase, m.errorMessage)
		}
		if cmd == nil {
			t.Fatal("setupDoneMsg: expected a status refresh command")
		}
		if msg, ok := cmd().(statusMsg); !ok || msg.state != StateNormal {
			t.Errorf("setupDoneMsg: refresh produced %#v, want statusMsg{StateNormal}", msg)
		}
	})

	t.Run("failure shows error", func(t *testing.T) {
		m := updateTestModel(StateUnknown, "")
		m.phase = PhaseWorking

		got, _ := m.Update(setupDoneMsg{err: errors.New("boom")})
		m = got.(model)
		if m.phase != PhaseIdle {
			t.Errorf("setupDoneMsg: phase = %q, want idle", m.phase)
		}
		if !strings.Contains(m.errorMessage, "Setup failed: boom") {
			t.Errorf("setupDoneMsg: error = %q, want it to contain %q", m.errorMessage, "Setup failed: boom")
		}
	})
}

func TestUpdate_ErrorMsg(t *testing.T) {
	m := updateTestModel(StateNormal, "")
	m.phase = PhaseWorking

	got, cmd := m.Update(errorMsg{message: "something broke"})
	m = got.(model)
	if m.phase != PhaseIdle || m.errorMessage != "something broke" {
		t.Errorf("errorMsg: got phase=%q error=%q, want idle/something broke", m.phase, m.errorMessage)
	}
	// The clear-error timer is scheduled but not run here.
	if cmd == nil {
		t.Error("errorMsg: expected a clear-error timer command")
	}
}

func TestUpdate_ClearErrorMsg(t *testing.T) {
	m := updateTestModel(StateNormal, "")
	m.errorMessage = "stale error"

	got, cmd := m.Update(clearErrorMsg{})
	m = got.(model)
	if m.errorMessage != "" {
		t.Errorf("clearErrorMsg: error = %q, want empty", m.errorMessage)
	}
	if cmd != nil {
		t.Error("clearErrorMsg: expected no follow-up command")
	}
}

func TestUpdate_WindowSizeMsg(t *testing.T) {
	m := updateTestModel(StateNormal, "")

	got, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = got.(model)
	if m.width != 100 || m.height != 30 {
		t.Errorf("WindowSizeMsg: got %dx%d, want 100x30", m.width, m.height)
	}
}

func TestUpdate_HelpKeys(t *testing.T) {
	m := updateTestModel(StateNormal, "")

	got, cmd := m.Update(keyMsg("h"))
	m = got.(model)
	if !m.showHelp || cmd != nil {
		t.Errorf("h: showHelp=%v cmd=%v, want true/nil", m.showHelp, cmd)
	}

	// esc closes help instead of quitting.
	got, cmd = m.Update(keyMsg("esc"))
	m = got.(model)
	if m.showHelp || isQuit(cmd) {
		t.Errorf("esc with help open: showHelp=%v quit=%v, want false/false", m.showHelp, isQuit(cmd))
	}

	// esc with help closed quits.
	if _, cmd = m.Update(keyMsg("esc")); !isQuit(cmd) {
		t.Error("esc with help closed: expected quit")
	}
}

func TestUpdate_QuitKeys(t *testing.T) {
	for _, phase := range []Phase{PhaseIdle, PhaseWorking} {
		for _, key := range []string{"q", "ctrl+c"} {
			m := updateTestModel(StateNormal, "")
			m.phase = phase
			if _, cmd := m.Update(keyMsg(key)); !isQuit(cmd) {
				t.Errorf("phase=%s key=%s: expected quit", phase, key)
			}
		}
	}
}

func TestUpdate_SpaceToggle(t *testing.T) {
	tests := []struct {
		state   SleepState
		wantCmd bool
	}{
		{StateNormal, true},
		{StateAwake, true},
		{StateUnknown, false},
	}
	for _, tt := range tests {
		m := updateTestModel(tt.state, "")
		// The toggle command is not run here.
		if _, cmd := m.Update(keyMsg(" ")); (cmd != nil) != tt.wantCmd {
			t.Errorf("state=%s: space produced cmd=%v, wantCmd=%v", tt.state, cmd != nil, tt.wantCmd)
		}
	}
}

func TestUpdate_RefreshKey(t *testing.T) {
	m := updateTestModel(StateUnknown, `{"ok":true,"state":"awake","disablesleep":1}`)

	_, cmd := m.Update(keyMsg("r"))
	if cmd == nil {
		t.Fatal("r: expected a status check command")
	}
	for _, msg := range runBatch(cmd) {
		if sm, ok := msg.(statusMsg); ok {
			if sm.state != StateAwake {
				t.Errorf("r: produced %#v, want statusMsg{StateAwake}", sm)
			}
			return
		}
	}
	t.Error("r: no statusMsg produced")
}

func TestUpdate_SetupKey(t *testing.T) {
	m := updateTestModel(StateNormal, "")
	// The setup command suspends the TUI for an interactive sudo prompt;
	// only its presence is checked, never executed.
	if _, cmd := m.Update(keyMsg("s")); cmd == nil {
		t.Error("s: expected a setup command")
	}
}

func TestUpdate_WorkingPhaseIgnoresKeys(t *testing.T) {
	for _, key := range []string{" ", "s", "h", "r"} {
		m := updateTestModel(StateNormal, "")
		m.phase = PhaseWorking

		got, cmd := m.Update(keyMsg(key))
		m = got.(model)
		if cmd != nil {
			t.Errorf("working phase key=%s: expected no command, got %v", key, cmd)
		}
		if m.showHelp || m.phase != PhaseWorking {
			t.Errorf("working phase key=%s: model changed (showHelp=%v phase=%q)", key, m.showHelp, m.phase)
		}
	}
}
