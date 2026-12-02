package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"nosleep/cli"
)

// SleepState represents the current sleep state.
type SleepState string

const (
	StateNormal  SleepState = "normal"
	StateAwake   SleepState = "awake"
	StateUnknown SleepState = "unknown"
)

// statusResponse is the JSON output from "nosleep.sh status --json".
type statusResponse struct {
	Ok           bool   `json:"ok"`
	State        string `json:"state"`
	Disablesleep int    `json:"disablesleep"`
	Error        string `json:"error,omitempty"`
}

// actionResponse is the JSON output from "nosleep.sh on/off/setup --json".
type actionResponse struct {
	Ok     bool   `json:"ok"`
	Action string `json:"action"`
	User   string `json:"user,omitempty"`
	Error  string `json:"error,omitempty"`
}

// ErrNeedsSetup reports that passwordless sudo is not configured. In --json
// mode the script uses "sudo -n" and, when sudo refuses, prints
// {"ok":false,"error":"needs_setup"} and exits with code 3 instead of prompting.
var ErrNeedsSetup = errors.New("setup required")

// Client wraps the nosleep.sh script and provides Go-native methods.
// The script is passed to bash directly, so no temp file is needed.
type Client struct {
	script []byte
}

// NewClient creates a Client that runs the embedded nosleep.sh.
func NewClient() *Client {
	return &Client{script: cli.Script}
}

// bashArgs builds the bash -c argument list: the script, then $0
// ("nosleep"), then the script's own arguments.
func (c *Client) bashArgs(args ...string) []string {
	return append([]string{"-c", string(c.script), "nosleep"}, args...)
}

// Status queries the current sleep state and returns a SleepState.
func (c *Client) Status() (SleepState, error) {
	out, err := c.run("status", "--json")

	// The script reports failures as JSON on stdout even with a non-zero
	// exit, so parse first and only fall back to the exec error.
	var resp statusResponse
	if jsonErr := json.Unmarshal([]byte(out), &resp); jsonErr != nil {
		if err != nil {
			return StateUnknown, fmt.Errorf("Status check failed: %w", err)
		}
		return StateUnknown, fmt.Errorf("failed to parse status JSON response: %w", jsonErr)
	}
	if !resp.Ok {
		return StateUnknown, fmt.Errorf("Status check failed: %s", resp.Error)
	}

	switch resp.State {
	case "awake":
		return StateAwake, nil
	case "normal":
		return StateNormal, nil
	default:
		return StateUnknown, nil
	}
}

// On disables system sleep (runs "nosleep.sh on").
func (c *Client) On() error {
	out, err := c.run("on", "--json")
	var resp actionResponse
	if jsonErr := json.Unmarshal([]byte(out), &resp); jsonErr != nil {
		if err != nil {
			return fmt.Errorf("Failed to disable sleep: %w", err)
		}
		return fmt.Errorf("failed to parse on JSON response: %w", jsonErr)
	}
	if resp.Error == "needs_setup" {
		return ErrNeedsSetup
	}
	if !resp.Ok {
		return fmt.Errorf("Failed to disable sleep: %s", resp.Error)
	}
	return nil
}

// Off re-enables system sleep (runs "nosleep.sh off").
func (c *Client) Off() error {
	out, err := c.run("off", "--json")
	var resp actionResponse
	if jsonErr := json.Unmarshal([]byte(out), &resp); jsonErr != nil {
		if err != nil {
			return fmt.Errorf("Failed to enable sleep: %w", err)
		}
		return fmt.Errorf("failed to parse off JSON response: %w", jsonErr)
	}
	if resp.Error == "needs_setup" {
		return ErrNeedsSetup
	}
	if !resp.Ok {
		return fmt.Errorf("Failed to enable sleep: %s", resp.Error)
	}
	return nil
}

// SetupCommand returns an *exec.Cmd for the setup command.
// This is not run via Client.run because setup needs an interactive
// terminal for the sudo password prompt — the TUI uses tea.ExecProcess.
func (c *Client) SetupCommand() *exec.Cmd {
	return exec.Command("/bin/bash", c.bashArgs("setup")...)
}

// run executes the nosleep.sh script with the given arguments and returns
// its stdout output. It uses a 5-second timeout to prevent hangs.
func (c *Client) run(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "/bin/bash", c.bashArgs(args...)...)
	// Run the script in its own process group and kill the whole group on
	// timeout: killing only bash would leave sudo/pmset children holding the
	// output pipes open, so Output() would block past the deadline.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
	// Backstop: if a child survives the group kill, close the pipes after
	// 1 second so Output() still returns.
	cmd.WaitDelay = time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()

	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("command timed out after 5 seconds: %w", context.DeadlineExceeded)
	}

	// Keep stderr for failures that never reached the script's JSON output.
	if err != nil && stderr.Len() > 0 {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}

	return string(out), err
}
