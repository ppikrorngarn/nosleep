package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"nosleep/cli"
)

// ruleTail is the fixed part of the sudoers line that follows the user name.
const ruleTail = "ALL=(ALL) NOPASSWD: /usr/bin/pmset -a disablesleep 0, /usr/bin/pmset -a disablesleep 1"

// bashSnippet sources the embedded nosleep.sh (NOSLEEP_SOURCE_ONLY=1 keeps its
// main from running, so nothing privileged executes) and evaluates snippet,
// returning its stdout. Extra args are passed as $2, $3, ... so arbitrary
// values cannot break the snippet's quoting. Only the pure helpers are
// exercised here — never sudo, pmset, visudo, or the setup write path.
func bashSnippet(t *testing.T, snippet string, args ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "nosleep.sh")
	if err := os.WriteFile(path, cli.Script, 0o755); err != nil {
		t.Fatalf("write embedded script: %v", err)
	}
	argv := append([]string{"-c", `source "$1"; ` + snippet, "nosleep-test", path}, args...)
	cmd := exec.Command("bash", argv...)
	cmd.Env = append(os.Environ(), "NOSLEEP_SOURCE_ONLY=1")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("bash snippet %q: %v\nstdout: %s", snippet, err, out)
	}
	return strings.TrimRight(string(out), "\n")
}

func TestSudoersRule(t *testing.T) {
	got := bashSnippet(t, `sudoers_rule alice`)
	want := "alice " + ruleTail
	if got != want {
		t.Errorf("sudoers_rule:\n got %q\nwant %q", got, want)
	}
}

func TestValidUsername(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"alice", true},
		{"bob.smith", true},
		{"carol_99", true},
		{"dave-m", true},
		{"", false},
		{"ALL", false},
		{"%admin", false},
		{"bad name", false},
		{"bad;name", false},
		{"bad\nname", false},
		{"bad/name", false},
		{"bad:name", false},
		{".hidden", false},
		{"-lead", false},
		{"root ALL=(ALL) NOPASSWD: /bin/sh", false},
	}
	for _, tc := range cases {
		got := bashSnippet(t, `if valid_username "$2"; then echo valid; else echo invalid; fi`, tc.name)
		want := "invalid"
		if tc.want {
			want = "valid"
		}
		if got != want {
			t.Errorf("valid_username(%q) = %s, want %s", tc.name, got, want)
		}
	}
}

func TestSudoersContentPreservesOtherAccounts(t *testing.T) {
	existing := "bob " + ruleTail
	got := bashSnippet(t, `printf '%s\n' "$2" | sudoers_content alice`, existing)
	want := existing + "\nalice " + ruleTail
	if got != want {
		t.Errorf("other account's rule not preserved:\n got %q\nwant %q", got, want)
	}
}

func TestSudoersContentReplacesStaleSameUserRule(t *testing.T) {
	existing := "alice ALL=(ALL) NOPASSWD: /usr/bin/pmset\nbob " + ruleTail
	got := bashSnippet(t, `printf '%s\n' "$2" | sudoers_content alice`, existing)
	want := "bob " + ruleTail + "\nalice " + ruleTail
	if got != want {
		t.Errorf("stale same-user rule not replaced cleanly:\n got %q\nwant %q", got, want)
	}
}

func TestSudoersContentEmptyFile(t *testing.T) {
	got := bashSnippet(t, `sudoers_content alice < /dev/null`)
	want := "alice " + ruleTail
	if got != want {
		t.Errorf("empty file:\n got %q\nwant %q", got, want)
	}
}

// A "." in a user name must not act as a wildcard and drop another account's rule.
func TestSudoersContentDotUsernameKeepsOthers(t *testing.T) {
	existing := "aXb " + ruleTail
	got := bashSnippet(t, `printf '%s\n' "$2" | sudoers_content a.b`, existing)
	want := existing + "\na.b " + ruleTail
	if got != want {
		t.Errorf("dot user name matched another account:\n got %q\nwant %q", got, want)
	}
}

// runEmbedded runs the embedded script the way `bash -c "$script" nosleep ...`
// does, with NOSLEEP_SOURCE_ONLY=1 when sourceOnly is set. Only "help" is ever
// passed, so nothing privileged can run even if the main guard regresses.
func runEmbedded(t *testing.T, sourceOnly bool) string {
	t.Helper()
	cmd := exec.Command("bash", "-c", string(cli.Script), "nosleep", "help")
	if sourceOnly {
		cmd.Env = append(os.Environ(), "NOSLEEP_SOURCE_ONLY=1")
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("bash -c script: %v\nstdout: %s", err, out)
	}
	return string(out)
}

// BASH_SOURCE is empty under `bash -c "$script"`, so main must not be gated on
// it: the script has to run there.
func TestMainRunsUnderBashC(t *testing.T) {
	if out := runEmbedded(t, false); !strings.Contains(out, "Usage:") {
		t.Errorf("main did not run under bash -c:\n%s", out)
	}
}

func TestSourceOnlySkipsMain(t *testing.T) {
	if out := runEmbedded(t, true); out != "" {
		t.Errorf("NOSLEEP_SOURCE_ONLY=1 still ran main:\n%s", out)
	}
}

// unsetup must remove only this user's rule and keep other accounts' rules.
func TestSudoersWithoutKeepsOtherAccounts(t *testing.T) {
	existing := "alice " + ruleTail + "\nbob " + ruleTail
	got := bashSnippet(t, `printf '%s\n' "$2" | sudoers_without alice`, existing)
	want := "bob " + ruleTail
	if got != want {
		t.Errorf("sudoers_without:\n got %q\nwant %q", got, want)
	}
}
