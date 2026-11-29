package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// writeTestScript creates an executable stand-in for nosleep.sh so client
// tests never run the real script (which calls pmset/sudo).
func writeTestScript(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "nosleep-test.sh")
	if err := os.WriteFile(path, []byte(content), 0755); err != nil {
		t.Fatalf("failed to write test script: %v", err)
	}
	return path
}

// TestRun_TimeoutKillsHungChild checks that run returns shortly after the
// 5-second deadline even when the script's child keeps the output pipes
// open, and that the child is killed rather than left running.
func TestRun_TimeoutKillsHungChild(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	// The background sleep inherits stdout, so killing only bash would
	// leave cmd.Output() blocked on the pipe until the sleep finishes.
	c := &Client{scriptPath: writeTestScript(t, `#!/bin/bash
sleep 30 &
echo $! > "$1"
sleep 30
`)}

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
	c := &Client{scriptPath: writeTestScript(t, `#!/bin/bash
echo '{"state":"normal","disablesleep":0}'
`)}

	state, err := c.Status()
	if err != nil {
		t.Fatalf("Status() failed: %v", err)
	}
	if state != StateNormal {
		t.Errorf("expected StateNormal, got %q", state)
	}
}
