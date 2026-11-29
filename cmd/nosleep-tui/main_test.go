package main

import "testing"

// TestQuitReminder_Awake checks that exiting with sleep disabled produces
// the exact one-line terminal reminder.
func TestQuitReminder_Awake(t *testing.T) {
	m := testModel(StateAwake, 0, 0)
	want := "Sleep is still disabled. Run `nosleep off` when done."
	if got := quitReminder(m); got != want {
		t.Errorf("quitReminder(awake) = %q, want %q", got, want)
	}
}

// TestQuitReminder_SilentWhenNotAwake checks that no reminder is printed
// when sleep is enabled or the state is unknown.
func TestQuitReminder_SilentWhenNotAwake(t *testing.T) {
	for _, state := range []SleepState{StateNormal, StateUnknown} {
		m := testModel(state, 0, 0)
		if got := quitReminder(m); got != "" {
			t.Errorf("state=%s: expected no reminder, got %q", state, got)
		}
	}
}
