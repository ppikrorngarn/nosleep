#!/usr/bin/env bash

# Tests for cli/nosleep.sh argument parsing and status parsing.
# pmset and sudo are stubbed on PATH, so these tests never touch real power
# settings or privileges. The setup command is deliberately not tested here:
# it writes to /etc/sudoers.d.

set -euo pipefail

tests_dir="$(cd "$(dirname "$0")" && pwd)"
nosleep="$tests_dir/../nosleep.sh"

workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

stubdir="$workdir/bin"
mkdir -p "$stubdir"

# pmset stub: every invocation writes a marker line to the log (so the harness
# can prove the stub, not the real pmset, ran); "-g" prints a canned listing
# (the SleepDisabled line only appears when STUB_SLEEP_DISABLED is set).
cat > "$stubdir/pmset" <<'STUB'
#!/usr/bin/env bash
printf 'STUB pmset %s\n' "$*" >> "$STUB_PMSET_LOG"
if [[ "${1:-}" == "-g" ]]; then
  echo "System-wide power settings:"
  if [[ -n "${STUB_SLEEP_DISABLED:-}" ]]; then
    printf ' SleepDisabled\t\t%s\n' "$STUB_SLEEP_DISABLED"
  fi
fi
STUB

# sudo stub: write a marker line, then run the command unprivileged instead of
# escalating.
cat > "$stubdir/sudo" <<'STUB'
#!/usr/bin/env bash
printf 'STUB sudo %s\n' "$*" >> "$STUB_SUDO_LOG"
exec "$@"
STUB

chmod +x "$stubdir/pmset" "$stubdir/sudo"
export PATH="$stubdir:$PATH"
export STUB_PMSET_LOG="$workdir/pmset.log"
export STUB_SUDO_LOG="$workdir/sudo.log"
: > "$STUB_PMSET_LOG"
: > "$STUB_SUDO_LOG"

failures=0

check_eq() {
  local name="$1" expected="$2" actual="$3"
  if [[ "$expected" == "$actual" ]]; then
    echo "ok - $name"
  else
    echo "FAIL - $name"
    echo "  expected: $expected"
    echo "  actual:   $actual"
    failures=$((failures + 1))
  fi
}

check_contains() {
  local name="$1" haystack="$2" needle="$3"
  if [[ "$haystack" == *"$needle"* ]]; then
    echo "ok - $name"
  else
    echo "FAIL - $name (missing: $needle)"
    echo "  got: $haystack"
    failures=$((failures + 1))
  fi
}

# --- argument parsing ---

out="$(bash "$nosleep" 2>&1)"
check_contains "no arguments shows usage" "$out" "Usage:"

out="$(bash "$nosleep" help 2>&1)"
check_contains "help shows usage" "$out" "Usage:"

out="$(bash "$nosleep" --help 2>&1)"
check_contains "--help shows usage" "$out" "Usage:"

out="$(bash "$nosleep" -h 2>&1)"
check_contains "-h shows usage" "$out" "Usage:"

if out="$(bash "$nosleep" bogus 2>&1)"; then status=0; else status=$?; fi
check_eq "invalid argument exits 1" "1" "$status"
check_contains "invalid argument reports the bad command" "$out" "Error: invalid argument 'bogus'."

# --- fail-closed guard ---
# The PATH stubs only intercept bare-name pmset/sudo calls. If the script
# invokes them by absolute path, the stubs are bypassed and status/on/off
# would touch real power settings. Detect that and skip those tests; the
# argument-parsing tests above never reach pmset/sudo. Comments and the
# sudoers rule text (which legitimately names /usr/bin/pmset) are stripped
# before matching.
script_code="$(sed -e 's/#.*//' -e '/NOPASSWD:/d' "$nosleep")"
unsafe=false
if printf '%s\n' "$script_code" | grep -Eq '/[[:alnum:]_./-]*(pmset|sudo)([^[:alnum:]_]|$)'; then
  unsafe=true
  echo "SKIP - status/on/off tests: $nosleep invokes pmset/sudo by absolute path, which bypasses the PATH stubs"
fi

if ! $unsafe; then
  # --- status parsing ---

  out="$(STUB_SLEEP_DISABLED=1 bash "$nosleep" status --json)"
  check_eq "status --json with SleepDisabled 1" '{"ok":true,"state":"awake","disablesleep":1}' "$out"

  # Independent guard: the first status call must have gone through the pmset
  # stub. If its marker is missing, the real pmset may have run — abort before
  # any on/off test could change the machine's sleep setting.
  if ! grep -q '^STUB pmset -g' "$STUB_PMSET_LOG"; then
    echo "ABORT - pmset stub did not run for status; refusing to run on/off tests" >&2
    exit 1
  fi

  out="$(STUB_SLEEP_DISABLED=0 bash "$nosleep" status --json)"
  check_eq "status --json with SleepDisabled 0" '{"ok":true,"state":"normal","disablesleep":0}' "$out"

  out="$(bash "$nosleep" status --json)"
  check_eq "status --json with no SleepDisabled line" '{"ok":true,"state":"normal","disablesleep":0}' "$out"

  out="$(STUB_SLEEP_DISABLED=1 bash "$nosleep" status)"
  check_eq "status text with SleepDisabled 1" "Sleep is DISABLED (nosleep is ON)." "$out"

  out="$(STUB_SLEEP_DISABLED=0 bash "$nosleep" status)"
  check_eq "status text with SleepDisabled 0" "Sleep is ENABLED (nosleep is OFF)." "$out"

  out="$(STUB_SLEEP_DISABLED=1 bash "$nosleep" --json status)"
  check_eq "--json before the command is still honoured" '{"ok":true,"state":"awake","disablesleep":1}' "$out"

  # --- on/off (stubbed sudo + pmset) ---

  out="$(bash "$nosleep" on --json)"
  check_eq "on --json reports success" '{"ok":true,"action":"on"}' "$out"
  check_contains "on calls pmset disablesleep 1" "$(cat "$STUB_PMSET_LOG")" "-a disablesleep 1"

  out="$(bash "$nosleep" off --json)"
  check_eq "off --json reports success" '{"ok":true,"action":"off"}' "$out"
  check_contains "off calls pmset disablesleep 0" "$(cat "$STUB_PMSET_LOG")" "-a disablesleep 0"

  out="$(bash "$nosleep" on)"
  check_contains "on without --json prints progress" "$out" "Disabling sleep..."
fi

if (( failures > 0 )); then
  echo "$failures test(s) failed"
  exit 1
fi
echo "All nosleep.sh tests passed"