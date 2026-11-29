package cli

import (
	"bytes"
	"testing"
)

// TestScriptEmbedded checks the go:embed wiring produces the bash script.
func TestScriptEmbedded(t *testing.T) {
	if len(Script) == 0 {
		t.Fatal("embedded script is empty")
	}
	if !bytes.HasPrefix(Script, []byte("#!/usr/bin/env bash")) {
		t.Error("embedded script does not start with the bash shebang")
	}
}
