package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

// version is stamped at build time via -ldflags "-X main.version=...".
var version = "dev"

// versionRequested reports whether args ask for the version instead of the TUI.
func versionRequested(args []string) bool {
	return len(args) > 0 && (args[0] == "--version" || args[0] == "version")
}

// main is the entry point for the NoSleep terminal UI.
func main() {
	if versionRequested(os.Args[1:]) {
		fmt.Printf("nosleep-tui %s\n", version)
		return
	}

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
