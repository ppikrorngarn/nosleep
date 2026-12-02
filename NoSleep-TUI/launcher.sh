#!/bin/bash
set -euo pipefail

# NoSleep-TUI.app launcher
# Opens Terminal.app and runs the bundled nosleep-tui binary

RESOURCES_DIR="$(cd "$(dirname "$0")/../Resources" && pwd)"
TUI_BINARY="$RESOURCES_DIR/nosleep-tui"

if [[ ! -f "$TUI_BINARY" ]]; then
    osascript -e 'display dialog "NoSleep TUI binary not found.\nPlease reinstall NoSleep TUI." buttons {"OK"} default button "OK" with icon stop with title "NoSleep TUI"'
    exit 1
fi

# Open Terminal.app and run the TUI in a new window.
# The path stays out of the script source: osascript hands it over as an `on run argv`
# item and `quoted form of` makes it a single safe shell word, so spaces or shell
# metacharacters in the install path cannot break or inject into the command.
osascript - "$TUI_BINARY" <<'EOF'
on run argv
    tell application "Terminal"
        activate
        do script quoted form of (item 1 of argv)
    end tell
end run
EOF
