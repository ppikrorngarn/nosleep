package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

// main is the entry point for the NoSleep terminal UI.
func main() {
	client := NewClient()

	p := tea.NewProgram(initialModel(client), tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error running program: %v\n", err)
		os.Exit(1)
	}

	if m, ok := finalModel.(model); ok {
		if reminder := quitReminder(m); reminder != "" {
			fmt.Println(reminder)
		}
	}
}

// quitReminder returns a one-line terminal reminder when the TUI exits with
// sleep still disabled, since the setting persists after the UI is gone.
func quitReminder(m model) string {
	if m.sleepState == StateAwake {
		return "Sleep is still disabled. Run `nosleep off` when done."
	}
	return ""
}
