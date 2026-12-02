#!/usr/bin/env bash

set -euo pipefail

# Replaced with the release tag by the release workflow.
NOSLEEP_VERSION="dev"

usage() {
  local script_name
  script_name="$(basename "$0")"

  cat <<EOF
Usage: ${script_name} [on|off|status|setup|unsetup|version|help]

Commands:
  on      Disable system sleep on macOS
  off     Re-enable system sleep on macOS
  status  Show whether sleep is currently disabled
  setup   Install a sudoers rule so on/off stop asking for a password
  unsetup Remove your sudoers rule installed by setup
  version Show the script version
  help    Show this message

Options:
  --json  Output machine-readable JSON (applies to on, off, status, setup, unsetup)

Examples:
  ./${script_name} status
  ./${script_name} on
  ./${script_name} off
  ./${script_name} setup
  ./${script_name} unsetup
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
  sudoers_without "$user" || return 1
  sudoers_rule "$user"
}

# Copy the drop-in on stdin without the given user's rule.
sudoers_without() {
  awk -v user="$1" '$1 != user'
}

# Read the current drop-in for this user's change: keep every other account's
# rule and pass the content through the given filter into the file named by $2.
# Returns 2 when there is no drop-in yet, 1 on any error.
read_sudoers_through() {
  local filter="$1" out="$2" user="$3" target="/etc/sudoers.d/nosleep"
  if /usr/bin/sudo test -f "$target"; then
    if ! /usr/bin/sudo cat "$target" | "$filter" "$user" > "$out"; then
      echo "Error: could not read $target; nothing was changed." >&2
      return 1
    fi
  elif /usr/bin/sudo /usr/bin/true; then
    return 2
  else
    # sudo itself failed, not a missing file: abort rather than risk dropping
    # another account's rules.
    echo "Error: could not check $target with sudo; nothing was changed." >&2
    return 1
  fi
}

# Install the content of the user-owned temp file $1 as /etc/sudoers.d/nosleep:
# stage a root-owned copy, check that copy with visudo, then rename it over the
# target. The temp file is always removed. Validating the root-owned copy, not
# the temp file, means a same-user process cannot swap the content between the
# check and the install; the dot in the staged name makes sudo ignore it until
# the rename.
install_sudoers_file() {
  local tmp="$1" target="/etc/sudoers.d/nosleep"
  local staged="${target}.new"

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

# Add this user's rule to /etc/sudoers.d/nosleep, keeping every other account's
# rule. Every step is checked explicitly so the function also fails cleanly when
# errexit is off (e.g. `setup_sudoers && echo ...`).
setup_sudoers() {
  local user="${USER:-}"
  if ! valid_username "$user"; then
    echo "Error: '${user}' is not a plain account name; refusing to write a sudoers rule." >&2
    return 1
  fi

  local tmp rc=0
  if ! tmp="$(mktemp)"; then
    echo "Error: could not create a temporary file." >&2
    return 1
  fi

  read_sudoers_through sudoers_content "$tmp" "$user" || rc=$?
  if (( rc == 2 )); then
    if ! sudoers_content "$user" < /dev/null > "$tmp"; then
      rm -f "$tmp"
      echo "Error: could not build the sudoers file; nothing was installed." >&2
      return 1
    fi
  elif (( rc != 0 )); then
    rm -f "$tmp"
    return 1
  fi

  install_sudoers_file "$tmp"
}

# Remove only this user's rule from /etc/sudoers.d/nosleep. Other accounts keep
# theirs; the file itself is deleted once no rule is left in it.
unsetup_sudoers() {
  local user="${USER:-}"
  if ! valid_username "$user"; then
    echo "Error: '${user}' is not a plain account name; refusing to change the sudoers rule." >&2
    return 1
  fi

  local tmp rc=0
  if ! tmp="$(mktemp)"; then
    echo "Error: could not create a temporary file." >&2
    return 1
  fi

  read_sudoers_through sudoers_without "$tmp" "$user" || rc=$?
  if (( rc == 2 )); then
    rm -f "$tmp"
    return 0
  elif (( rc != 0 )); then
    rm -f "$tmp"
    return 1
  fi

  if ! grep -q '[^[:space:]]' "$tmp"; then
    rm -f "$tmp"
    if ! /usr/bin/sudo /bin/rm -f /etc/sudoers.d/nosleep; then
      echo "Error: could not remove /etc/sudoers.d/nosleep." >&2
      return 1
    fi
    return 0
  fi

  install_sudoers_file "$tmp"
}

main() {
  require_macos "$@"

  local script_name
  script_name="$(basename "$0")"

  # One pass over the arguments: at most one command plus --json. The first
  # unknown argument or second command is reported instead of being ignored.
  local command="" json_output=false bad="" arg
  for arg in "$@"; do
    case "$arg" in
      --json)
        json_output=true
        ;;
      on|off|status|setup|unsetup|version|help|-h|--help)
        if [[ -z "$command" ]]; then
          command="$arg"
        elif [[ -z "$bad" ]]; then
          bad="$arg"
        fi
        ;;
      *)
        [[ -n "$bad" ]] || bad="$arg"
        ;;
    esac
  done

  if [[ -n "$bad" ]]; then
    if $json_output; then
      json_error "invalid argument '${bad}'"
    fi
    echo "Error: invalid argument '${bad}'." >&2
    usage >&2
    exit 1
  fi

  case "${command:-help}" in
    on|off)
      local value=0 message="Enabling sleep..."
      if [[ "$command" == "on" ]]; then
        value=1 message="Disabling sleep..."
      fi
      if $json_output; then
        json_set_disablesleep "$value" "$command"
      else
        echo "$message"
        /usr/bin/sudo /usr/bin/pmset -a disablesleep "$value"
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
    unsetup)
      if $json_output; then
        local err
        if err="$(unsetup_sudoers 2>&1 >/dev/null)"; then
          echo '{"ok":true,"action":"unsetup"}'
        else
          json_error "${err:-failed to update /etc/sudoers.d/nosleep}"
        fi
      else
        echo "Removing password-less nosleep setup for user '${USER:-}'..."
        unsetup_sudoers
        echo "Done. '${script_name} on' and '${script_name} off' will ask for a password again."
      fi
      ;;
    version)
      if $json_output; then
        echo "{\"ok\":true,\"version\":\"${NOSLEEP_VERSION}\"}"
      else
        echo "nosleep ${NOSLEEP_VERSION}"
      fi
      ;;
    help|-h|--help)
      usage
      ;;
  esac
}

# Run main unless the caller opts out with NOSLEEP_SOURCE_ONLY=1 (e.g. unit
# tests sourcing the helpers). An explicit opt-out also works under
# `bash -c "$script" nosleep ...`, where BASH_SOURCE is empty.
if [[ "${NOSLEEP_SOURCE_ONLY:-}" != "1" ]]; then
  main "$@"
fi
