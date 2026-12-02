package main

import (
	"bytes"
	"errors"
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
	c := testClient(`echo '{"ok":true,"state":"normal","disablesleep":0}'`)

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

// TestOnOff_NeedsSetup checks that the script's needs_setup reply (exit 3)
// becomes ErrNeedsSetup instead of a generic failure.
func TestOnOff_NeedsSetup(t *testing.T) {
	c := testClient(`echo '{"ok":false,"error":"needs_setup"}'; exit 3`)
	if err := c.On(); !errors.Is(err, ErrNeedsSetup) {
		t.Errorf("On() = %v, want ErrNeedsSetup", err)
	}
	if err := c.Off(); !errors.Is(err, ErrNeedsSetup) {
		t.Errorf("Off() = %v, want ErrNeedsSetup", err)
	}
}

// TestOn_JSONFailureSurfacesScriptError checks that a non-zero exit with an
// ok:false JSON object surfaces the script's error string, wrapped once.
func TestOn_JSONFailureSurfacesScriptError(t *testing.T) {
	c := testClient("printf '%s\\n' '{\"ok\":false,\"error\":\"sudo: a password is required\"}'\nexit 1\n")
	err := c.On()
	if err == nil {
		t.Fatal("expected an error from On()")
	}
	want := "Failed to disable sleep: sudo: a password is required"
	if err.Error() != want {
		t.Errorf("got %q, want %q", err.Error(), want)
	}
}

// TestOff_JSONFailureSurfacesScriptError is the off counterpart.
func TestOff_JSONFailureSurfacesScriptError(t *testing.T) {
	c := testClient("printf '%s\\n' '{\"ok\":false,\"error\":\"sudo: a password is required\"}'\nexit 1\n")
	err := c.Off()
	if err == nil {
		t.Fatal("expected an error from Off()")
	}
	want := "Failed to enable sleep: sudo: a password is required"
	if err.Error() != want {
		t.Errorf("got %q, want %q", err.Error(), want)
	}
}

// TestStatus_JSONFailureSurfacesScriptError checks the status failure object.
func TestStatus_JSONFailureSurfacesScriptError(t *testing.T) {
	c := testClient("printf '%s\\n' '{\"ok\":false,\"error\":\"pmset exploded\"}'\nexit 1\n")
	state, err := c.Status()
	if err == nil {
		t.Fatal("expected an error from Status()")
	}
	if state != StateUnknown {
		t.Errorf("expected StateUnknown, got %s", state)
	}
	want := "Status check failed: pmset exploded"
	if err.Error() != want {
		t.Errorf("got %q, want %q", err.Error(), want)
	}
}

// TestStatus_Success checks the ok:true status shapes still parse.
func TestStatus_Success(t *testing.T) {
	for _, tc := range []struct {
		json string
		want SleepState
	}{
		{`{"ok":true,"state":"awake","disablesleep":1}`, StateAwake},
		{`{"ok":true,"state":"normal","disablesleep":0}`, StateNormal},
	} {
		c := testClient("printf '%s\\n' '" + tc.json + "'\n")
		state, err := c.Status()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if state != tc.want {
			t.Errorf("json=%s: got %s, want %s", tc.json, state, tc.want)
		}
	}
}

// TestOn_Success checks the ok:true action shape.
func TestOn_Success(t *testing.T) {
	c := testClient("printf '%s\\n' '{\"ok\":true,\"action\":\"on\"}'\n")
	if err := c.On(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestOn_NonJSONFailureIncludesStderr checks that failures which never reach
// the script's JSON output (e.g. bash itself failing) still show stderr
// instead of a bare "exit status 1".
func TestOn_NonJSONFailureIncludesStderr(t *testing.T) {
	c := testClient("echo 'bash: boom' >&2\nexit 1\n")
	err := c.On()
	if err == nil {
		t.Fatal("expected an error from On()")
	}
	if !strings.Contains(err.Error(), "bash: boom") {
		t.Errorf("expected stderr text in error, got %q", err.Error())
	}
	if !strings.HasPrefix(err.Error(), "Failed to disable sleep: ") {
		t.Errorf("expected a single client wrap, got %q", err.Error())
	}
}

// TestOn_InvalidJSON checks the parse-error path on an otherwise clean exit.
func TestOn_InvalidJSON(t *testing.T) {
	c := testClient("echo 'not json'\n")
	err := c.On()
	if err == nil {
		t.Fatal("expected an error from On()")
	}
	if !strings.Contains(err.Error(), "failed to parse on JSON response") {
		t.Errorf("expected parse error, got %q", err.Error())
	}
}

// TestCheckStatus_NoDoubleWrap checks that the command layer passes the
// client's message through instead of wrapping it a second time.
func TestCheckStatus_NoDoubleWrap(t *testing.T) {
	c := testClient("printf '%s\\n' '{\"ok\":false,\"error\":\"pmset exploded\"}'\nexit 1\n")
	msg := checkStatus(c)()
	em, ok := msg.(errorMsg)
	if !ok {
		t.Fatalf("expected errorMsg, got %T", msg)
	}
	want := "Status check failed: pmset exploded"
	if em.message != want {
		t.Errorf("got %q, want %q", em.message, want)
	}
}

// TestSetDisabled_SendsCorrectCommand checks that SetDisabled runs "on" when
// disabling sleep and "off" when re-enabling it.
func TestSetDisabled_SendsCorrectCommand(t *testing.T) {
	c := testClient(`[ "$1 $2" = "on --json" ] || [ "$1 $2" = "off --json" ] || exit 9; printf '{"ok":true,"action":"%s"}' "$1"; echo "$1" > "$NOSLEEP_TEST_ARGS"`)
	argsFile := filepath.Join(t.TempDir(), "args")
	t.Setenv("NOSLEEP_TEST_ARGS", argsFile)
	for _, tc := range []struct {
		disabled bool
		want     string
	}{{true, "on"}, {false, "off"}} {
		if err := c.SetDisabled(tc.disabled); err != nil {
			t.Fatalf("SetDisabled(%v): %v", tc.disabled, err)
		}
		got, _ := os.ReadFile(argsFile)
		if strings.TrimSpace(string(got)) != tc.want {
			t.Errorf("SetDisabled(%v) ran %q, want %q", tc.disabled, strings.TrimSpace(string(got)), tc.want)
		}
	}
}
