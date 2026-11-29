package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"nosleep/cli"
)

// testClient returns a Client that runs a stand-in script instead of
// nosleep.sh, so client tests never call pmset or sudo.
func testClient(script string) *Client {
	return &Client{script: []byte(script)}
}

// TestRun_TimeoutKillsHungChild checks that run returns shortly after the
// 5-second deadline even when the script's child keeps the output pipes
// open, and that the child is killed rather than left running.
func TestRun_TimeoutKillsHungChild(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	// The background sleep inherits stdout, so killing only bash would
	// leave cmd.Output() blocked on the pipe until the sleep finishes.
	c := testClient(`sleep 30 &
echo $! > "$1"
sleep 30
`)

	start := time.Now()
	_, err := c.run(pidFile)
	elapsed := time.Since(start)

	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout error, got %v", err)
	}
	// 5s deadline + 1s WaitDelay, with slack for scheduling.
	if elapsed > 8*time.Second {
		t.Errorf("run blocked past the timeout: took %v", elapsed)
	}

	data, readErr := os.ReadFile(pidFile)
	if readErr != nil {
		t.Fatalf("script did not record child pid: %v", readErr)
	}
	pid, convErr := strconv.Atoi(strings.TrimSpace(string(data)))
	if convErr != nil {
		t.Fatalf("invalid child pid %q: %v", data, convErr)
	}
	// The killed child may linger briefly as a zombie before init reaps it.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if killErr := syscall.Kill(pid, 0); killErr != nil {
			break // child is gone
		}
		if time.Now().After(deadline) {
			t.Errorf("grandchild process %d survived the timeout kill", pid)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestRun_NormalOutput checks that a script which exits promptly still
// returns its output with the process-group and Cancel settings in place.
func TestRun_NormalOutput(t *testing.T) {
	c := testClient(`echo '{"state":"normal","disablesleep":0}'`)

	state, err := c.Status()
	if err != nil {
		t.Fatalf("Status() failed: %v", err)
	}
	if state != StateNormal {
		t.Errorf("expected StateNormal, got %q", state)
	}
}

// TestRun_ScriptNameAndArgs checks the bash -c wiring: the script sees
// $0 == "nosleep" (so it names itself sensibly in messages) and the command
// arguments as $1+.
func TestRun_ScriptNameAndArgs(t *testing.T) {
	c := testClient(`printf '%s|%s|%s' "$0" "$1" "$2"`)

	out, err := c.run("status", "--json")
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	if want := "nosleep|status|--json"; out != want {
		t.Errorf("expected %q, got %q", want, out)
	}
}

// TestNewClient_UsesEmbeddedScript checks that NewClient runs the script
// embedded from cli/nosleep.sh, so the binary can never carry a stale copy.
func TestNewClient_UsesEmbeddedScript(t *testing.T) {
	want, err := os.ReadFile("../../cli/nosleep.sh")
	if err != nil {
		t.Fatalf("failed to read cli/nosleep.sh: %v", err)
	}
	if got := NewClient().script; !bytes.Equal(got, want) || !bytes.Equal(got, cli.Script) {
		t.Error("NewClient does not use the embedded cli/nosleep.sh")
	}
}

// TestSetupCommand_RunsEmbeddedScript checks that setup runs the embedded
// script through bash -c, with no temp file involved.
func TestSetupCommand_RunsEmbeddedScript(t *testing.T) {
	cmd := NewClient().SetupCommand()

	if cmd.Path != "/bin/bash" {
		t.Errorf("expected /bin/bash, got %q", cmd.Path)
	}
	want := []string{"/bin/bash", "-c", string(cli.Script), "nosleep", "setup"}
	if len(cmd.Args) != len(want) {
		t.Fatalf("expected %d args, got %d", len(want), len(cmd.Args))
	}
	for i := range want {
		if cmd.Args[i] != want[i] {
			t.Errorf("arg %d: expected %q, got %q", i, want[i], cmd.Args[i])
		}
	}
}
