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

// TestVersionRequested checks that only a leading version argument asks for
// the version; anything else must start the TUI as before.
func TestVersionRequested(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want bool
	}{
		{"no args", nil, false},
		{"empty args", []string{}, false},
		{"double dash", []string{"--version"}, true},
		{"subcommand", []string{"version"}, true},
		{"with extra args", []string{"--version", "extra"}, true},
		{"not first", []string{"other", "--version"}, false},
		{"unrelated flag", []string{"--json"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := versionRequested(tc.args); got != tc.want {
				t.Errorf("versionRequested(%v) = %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}
