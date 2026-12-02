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
  if err="$(LC_ALL=C /usr/bin/sudo -n /usr/bin/pmset -a disablesleep "$1" 2>&1)"; then
    echo "{\"ok\":true,\"action\":\"$2\"}"
  elif [[ "$err" == *"a password is required"* ]]; then
    echo '{"ok":false,"error":"needs_setup"}'
    exit 3
  else
    json_error "${err:-pmset -a disablesleep $1 failed}"
  fi
}

sleep_disabled_value() {
  /usr/bin/pmset -g | awk '$1 == "SleepDisabled" { print $2; exit }'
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

# The one sudoers rule line granted to a user. Both exact commands are listed so
# the rule covers precisely what `on` and `off` run.
sudoers_rule() {
  printf '%s ALL=(ALL) NOPASSWD: /usr/bin/pmset -a disablesleep 0, /usr/bin/pmset -a disablesleep 1\n' "$1"
}

# USER comes from the environment, so it is untrusted: accept only a plain
# account name (no whitespace or sudoers metacharacters) and not the "ALL" alias.
valid_username() {
  [[ "$1" != "ALL" && "$1" =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]*$ ]]
}

# Build the new drop-in content from the existing file on stdin: keep every other
# account's rule, drop any stale rule for this user, then add the canonical one.
sudoers_content() {
  local user="$1"
  awk -v user="$user" '$1 != user' || return 1
  sudoers_rule "$user"
}

# Write /etc/sudoers.d/nosleep safely: validate the user, build the content in a
# temp file, install a root-owned staging copy, check that copy with visudo,
# then rename it over the target. Another account's existing rule is preserved
# rather than overwritten. Every step is checked explicitly so the function
# also fails cleanly when errexit is off (e.g. `setup_sudoers && echo ...`).
setup_sudoers() {
  local user="${USER:-}"
  if ! valid_username "$user"; then
    echo "Error: '${user}' is not a plain account name; refusing to write a sudoers rule." >&2
    return 1
  fi

  local target="/etc/sudoers.d/nosleep"
  local staged="${target}.new"
  local tmp
  if ! tmp="$(mktemp)"; then
    echo "Error: could not create a temporary file." >&2
    return 1
  fi

  if /usr/bin/sudo test -f "$target"; then
    if ! /usr/bin/sudo cat "$target" | sudoers_content "$user" > "$tmp"; then
      rm -f "$tmp"
      echo "Error: could not read $target; nothing was installed." >&2
      return 1
    fi
  elif /usr/bin/sudo /usr/bin/true; then
    if ! sudoers_content "$user" < /dev/null > "$tmp"; then
      rm -f "$tmp"
      echo "Error: could not build the sudoers file; nothing was installed." >&2
      return 1
    fi
  else
    # sudo itself failed, not a missing file: abort rather than risk dropping
    # another account's rules.
    rm -f "$tmp"
    echo "Error: could not check $target with sudo; nothing was installed." >&2
    return 1
  fi

  # Validate the root-owned copy, not the user-owned temp file: otherwise a
  # same-user process could swap the temp content between the check and the
  # install. The dot in the staged name makes sudo ignore it until the rename.
  if ! /usr/bin/sudo /usr/bin/install -m 0440 -o root -g wheel "$tmp" "$staged"; then
    rm -f "$tmp"
    echo "Error: could not stage the sudoers file; nothing was installed." >&2
    return 1
  fi
  rm -f "$tmp"

  if ! /usr/bin/sudo /usr/sbin/visudo -cf "$staged"; then
    /usr/bin/sudo /bin/rm -f "$staged"
    echo "Error: generated sudoers file failed validation; nothing was installed." >&2
    return 1
  fi

  if ! /usr/bin/sudo /bin/mv -f "$staged" "$target"; then
    /usr/bin/sudo /bin/rm -f "$staged"
    echo "Error: could not install the sudoers file." >&2
    return 1
  fi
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
        /usr/bin/sudo /usr/bin/pmset -a disablesleep 1
      fi
      ;;
    off)
      if $json_output; then
        json_set_disablesleep 0 off
      else
        echo "Enabling sleep..."
        /usr/bin/sudo /usr/bin/pmset -a disablesleep 0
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
        if err="$(setup_sudoers 2>&1 >/dev/null)"; then
          echo "{\"ok\":true,\"action\":\"setup\",\"user\":\"${USER}\"}"
        else
          json_error "${err:-failed to install /etc/sudoers.d/nosleep}"
        fi
      else
        echo "Setting up password-less nosleep for user '${USER:-}'..."
        setup_sudoers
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

# Run main unless the caller opts out with NOSLEEP_SOURCE_ONLY=1 (e.g. unit
# tests sourcing the helpers). An explicit opt-out also works under
# `bash -c "$script" nosleep ...`, where BASH_SOURCE is empty.
if [[ "${NOSLEEP_SOURCE_ONLY:-}" != "1" ]]; then
  main "$@"
fi
