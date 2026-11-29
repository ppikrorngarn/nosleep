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

// TestNewClient_ExtractsEmbeddedScript checks that NewClient writes the
// embedded script to an executable temp file byte-identical to the source
// cli/nosleep.sh, so the binary can never carry a stale copy.
// The script is only written and read here, never executed.
func TestNewClient_ExtractsEmbeddedScript(t *testing.T) {
	c, err := NewClient()
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer c.Cleanup()

	got, err := os.ReadFile(c.scriptPath)
	if err != nil {
		t.Fatalf("failed to read extracted script: %v", err)
	}
	want, err := os.ReadFile("../../cli/nosleep.sh")
	if err != nil {
		t.Fatalf("failed to read cli/nosleep.sh: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Error("extracted script differs from cli/nosleep.sh")
	}

	info, err := os.Stat(c.scriptPath)
	if err != nil {
		t.Fatalf("failed to stat extracted script: %v", err)
	}
	if info.Mode().Perm()&0111 == 0 {
		t.Errorf("extracted script is not executable: %v", info.Mode().Perm())
	}
}

// TestCleanup_RemovesScript checks that Cleanup deletes the temp script file.
func TestCleanup_RemovesScript(t *testing.T) {
	c, err := NewClient()
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	path := c.scriptPath

	c.Cleanup()

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("expected temp script to be removed, stat err = %v", err)
	}
}
