#!/usr/bin/env bash

set -euo pipefail

usage() {
  local script_name
  script_name="$(basename "$0")"

  cat <<EOF
Usage: ${script_name} [on|off|status|setup|help]

Commands:
  on      Disable system sleep on macOS
  off     Re-enable system sleep on macOS
  status  Show whether sleep is currently disabled
  setup   Install a sudoers rule so on/off stop asking for a password
  help    Show this message

Options:
  --json  Output machine-readable JSON (applies to on, off, status, setup)

Examples:
  ./${script_name} status
  ./${script_name} on
  ./${script_name} off
  ./${script_name} setup
  ./${script_name} status --json
EOF
}

require_macos() {
  if [[ "$(uname -s)" != "Darwin" ]]; then
    if use_json "$@"; then
      json_error "nosleep.sh only supports macOS."
    fi
    echo "Error: nosleep.sh only supports macOS." >&2
    exit 1
  fi
}

# Print one JSON failure object and exit non-zero, so --json callers always
# get a parseable error message instead of an empty stdout.
json_error() {
  local msg
  msg="$(printf '%s' "$1" \
    | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g' -e $'s/\t/\\\\t/g' -e $'s/\r/\\\\r/g' \
    | awk 'NR > 1 { printf "\\n" } { printf "%s", $0 }')"
  printf '{"ok":false,"error":"%s"}\n' "$msg"
  exit 1
}

# Apply disablesleep in --json mode. sudo -n never prompts on the terminal; a
# refusal means passwordless sudo is not set up, reported as needs_setup with
# exit code 3. Any other failure is reported with its own message.
json_set_disablesleep() {
  local err
  if err="$(LC_ALL=C sudo -n pmset -a disablesleep "$1" 2>&1)"; then
    echo "{\"ok\":true,\"action\":\"$2\"}"
  elif [[ "$err" == *"a password is required"* ]]; then
    echo '{"ok":false,"error":"needs_setup"}'
    exit 3
  else
    json_error "${err:-pmset -a disablesleep $1 failed}"
  fi
}

sleep_disabled_value() {
  pmset -g | awk '$1 == "SleepDisabled" { print $2; exit }'
}

# Check if --json flag is present in arguments
use_json() {
  local arg
  for arg in "$@"; do
    if [[ "$arg" == "--json" ]]; then
      return 0
    fi
  done
  return 1
}

main() {
  require_macos "$@"

  local script_name
  script_name="$(basename "$0")"

  # Extract command (first non-flag argument)
  local command="help"
  local arg
  for arg in "$@"; do
    if [[ "$arg" != "--" && "$arg" != --* ]]; then
      command="$arg"
      break
    fi
  done

  local json_output=false
  if use_json "$@"; then
    json_output=true
  fi

  case "$command" in
    on)
      if $json_output; then
        json_set_disablesleep 1 on
      else
        echo "Disabling sleep..."
        sudo pmset -a disablesleep 1
      fi
      ;;
    off)
      if $json_output; then
        json_set_disablesleep 0 off
      else
        echo "Enabling sleep..."
        sudo pmset -a disablesleep 0
      fi
      ;;
    status)
      local disabled
      if $json_output; then
        if ! disabled="$(sleep_disabled_value 2>&1)"; then
          json_error "${disabled:-failed to read SleepDisabled from pmset}"
        fi
        if [[ "${disabled:-0}" == "1" ]]; then
          echo '{"ok":true,"state":"awake","disablesleep":1}'
        else
          echo '{"ok":true,"state":"normal","disablesleep":0}'
        fi
      else
        disabled="$(sleep_disabled_value)"
        if [[ "${disabled:-0}" == "1" ]]; then
          echo "Sleep is DISABLED (nosleep is ON)."
        else
          echo "Sleep is ENABLED (nosleep is OFF)."
        fi
      fi
      ;;
    setup)
      if $json_output; then
        local err
        if err="$(echo "${USER} ALL=(ALL) NOPASSWD: /usr/bin/pmset -a disablesleep 0, /usr/bin/pmset -a disablesleep 1" | sudo tee /etc/sudoers.d/nosleep 2>&1 >/dev/null)"; then
          echo "{\"ok\":true,\"action\":\"setup\",\"user\":\"${USER}\"}"
        else
          json_error "${err:-failed to write /etc/sudoers.d/nosleep}"
        fi
      else
        echo "Setting up password-less nosleep for user '${USER}'..."
        echo "${USER} ALL=(ALL) NOPASSWD: /usr/bin/pmset -a disablesleep 0, /usr/bin/pmset -a disablesleep 1" | sudo tee /etc/sudoers.d/nosleep > /dev/null
        echo "Done. You can now run '${script_name} on' and '${script_name} off' without a password."
      fi
      ;;
    help|-h|--help)
      usage
      ;;
    *)
      if $json_output; then
        json_error "invalid argument '${command}'"
      fi
      echo "Error: invalid argument '${command}'." >&2
      usage >&2
      exit 1
      ;;
  esac
}

main "$@"
