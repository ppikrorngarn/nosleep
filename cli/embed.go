// Package cli embeds nosleep.sh so consumers build it straight from source,
// with no copy or generate step.
package cli

import _ "embed"

//go:embed nosleep.sh
var Script []byte
