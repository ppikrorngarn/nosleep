# nosleep

A tiny macOS shell script (with a TUI and a menu bar GUI) for toggling system sleep with `pmset`.

It is intended for cases where you need a system-level sleep toggle, including lid-closed use, rather than a temporary per-process keep-awake command.

## Choose Your Interface

NoSleep ships in a few flavors — pick whichever feels most comfortable:

| Interface | Best for | How to run |
|-----------|----------|------------|
| **Bash script** (`cli/nosleep.sh`) | Minimalists who like one-liners and shell history | `./cli/nosleep.sh on` |
| **TUI dashboard** | People who want a keyboard-driven visual interface | `make run` |
| **TUI Mac app** (`NoSleep-TUI.app`) | The TUI, as a double-clickable app (opens in Terminal) | `make tui-app`, then copy to `/Applications` |
| **Menu bar GUI** | A menu bar icon with a keep-awake popover | `make gui` |

All of these call into the same `nosleep.sh` under the hood — the TUI and both apps just embed it for convenience, so behavior is identical across them. Pick whichever fits your workflow.

## Usage

```bash
chmod +x cli/nosleep.sh
./cli/nosleep.sh on
./cli/nosleep.sh off
./cli/nosleep.sh status
./cli/nosleep.sh setup
./cli/nosleep.sh unsetup
./cli/nosleep.sh version
./cli/nosleep.sh help
```

## What It Does

- `on` runs `sudo pmset -a disablesleep 1`
- `off` runs `sudo pmset -a disablesleep 0`
- `status` reads the current `disablesleep` value from `pmset`
- `setup` installs a sudoers rule so `on`/`off` stop asking for a password
- `unsetup` removes your sudoers rule (rules other accounts added are kept)
- `version` prints the script version
- `help` shows the usage message

All commands accept `--json` for machine-readable output:

```bash
./cli/nosleep.sh status --json   # {"ok":true,"state":"awake","disablesleep":1}
./cli/nosleep.sh on --json       # {"ok":true,"action":"on"}
./cli/nosleep.sh off --json      # {"ok":true,"action":"off"}
./cli/nosleep.sh setup --json    # {"ok":true,"action":"setup","user":"yourname"}
./cli/nosleep.sh unsetup --json  # {"ok":true,"action":"unsetup"}
./cli/nosleep.sh version --json  # {"ok":true,"version":"v1.1.1"}
```

In `--json` mode a failure always prints exactly one JSON object with an error message and exits non-zero, e.g. `{"ok":false,"error":"pmset: ..."}`.

`on` and `off` run `sudo -n` in `--json` mode, so they never prompt for a password. If passwordless sudo is not set up, they print `{"ok":false,"error":"needs_setup"}` and exit with code `3` — run `setup` first. The TUI and GUI read this same result to show their "setup required" state.

## Example Scenarios

- Running a long local job or server while the Mac is closed and away from a charger.
- Allowing longer-running work such as app builds, model training, or other compute-heavy tasks to continue while you are in transit or moving between meetings.
- Keeping a remote session, file transfer, or other background task alive when normal sleep would interrupt it.
- Temporarily preventing sleep on a machine used as a small home server, lab machine, or automation host.
- Using a Mac in a setup where `caffeinate` is not sufficient and you intentionally need sleep disabled at the system level.

## How This Differs From `caffeinate`

`caffeinate` is commonly used to keep a Mac awake while a process is running or while the display remains open, but it does not change the underlying system sleep setting in the same way.

This script uses `pmset` to change the system `disablesleep` setting directly. In practice, that means it can continue preventing sleep in situations where `caffeinate` is not the right tool, including lid-closed use and operation on battery power without a charger connected.

## Safety

- This changes a system-level power setting, not just a single terminal session.
- If left enabled, your Mac can remain awake with the lid fully closed and while not connected to power.
- This can increase battery drain and may cause the laptop to become hot, especially if it is placed in a bag or another poorly ventilated space.
- Use it only when you intentionally need this behavior, and run `off` as soon as you are done.

## Notes

- macOS only
- `on` and `off` use `sudo`, so they may prompt for an administrator password; with `--json` they use `sudo -n` and report `needs_setup` instead of prompting
- running the script with no arguments shows the usage message
- `-a` applies the setting to all power profiles
- set `NOSLEEP_SOURCE_ONLY=1` to load the script's functions without running a command (used by the tests and when embedding the script)

## Optional Install

If you want to call it as `nosleep` from anywhere:

```bash
chmod +x cli/nosleep.sh
sudo ln -s "$(pwd)/cli/nosleep.sh" /usr/local/bin/nosleep
```

This requires administrator access because `/usr/local/bin` is a system directory.

> **Apple Silicon note:** On Apple Silicon Macs, `/usr/local/bin` may not be in your `$PATH` (Homebrew uses `/opt/homebrew/bin` by default). You can either add `/usr/local/bin` to your `PATH`, or symlink into `/opt/homebrew/bin` instead.

## Skip Password Prompts

The easiest way:

```bash
./cli/nosleep.sh setup
```

This creates a sudoers drop-in file for the current user. You'll enter your password once during setup — after that, `on` and `off` work without prompting. In the menu bar GUI, the same step is **Set Up Now**. To remove the rule later, run `./cli/nosleep.sh unsetup`.

`setup` validates the rule with `visudo` before installing it as `root:wheel` with mode `0440`, and it keeps any rule another account already added instead of overwriting the file.

You can also do it manually for a single user or an entire group. Write the rule to a temp file, check it with `visudo -cf`, then install it with the right owner and mode:

```bash
# Allow all admin-group users to run pmset without password
tmp="$(mktemp)"
echo "%admin ALL=(ALL) NOPASSWD: /usr/bin/pmset -a disablesleep 0, /usr/bin/pmset -a disablesleep 1" > "$tmp"
sudo visudo -cf "$tmp" && sudo install -m 0440 -o root -g wheel "$tmp" /etc/sudoers.d/nosleep
rm -f "$tmp"
```

Or limit it to a single user (this replaces the whole file):

```bash
tmp="$(mktemp)"
echo "$USER ALL=(ALL) NOPASSWD: /usr/bin/pmset -a disablesleep 0, /usr/bin/pmset -a disablesleep 1" > "$tmp"
sudo visudo -cf "$tmp" && sudo install -m 0440 -o root -g wheel "$tmp" /etc/sudoers.d/nosleep
rm -f "$tmp"
```

This creates a drop-in file under `/etc/sudoers.d/`, which is safer than editing `/etc/sudoers` directly. The `status` command does not use `sudo`, so it is unaffected.

## Tests

```bash
make test
```

Runs the TUI's Go tests, the `nosleep.sh` script tests (with `pmset` and `sudo` stubbed on `PATH`, so nothing touches real power settings), and the GUI unit tests. The script tests fail closed: if `nosleep.sh` ever invokes `pmset` or `sudo` by absolute path (which would bypass the `PATH` stubs), the status/on/off tests are skipped with a `SKIP` line instead of running. The GUI tests need Xcode and XcodeGen, just like `make gui`.

## Automated Builds

Releases are automatically built and published to GitHub Releases when a new tag is pushed. The workflow runs `make test` first, then builds the CLI script, the TUI binary, the TUI Mac app, and the menu bar GUI.

Builds take the version from the latest git tag (`git describe --tags`): the TUI's `--version` flag and both app bundles report it. The release workflow also stamps it into `nosleep.sh`, so the script's `version` command reports it in released assets and `dev` in a source checkout.

To create a new release:
1. Create and push a new tag: `git tag v1.2.3`
2. Push the tag: `git push origin v1.2.3`
3. GitHub Actions will automatically build and create a release with four assets:
   - `nosleep-cli-only.zip` — just the `nosleep.sh` script
   - `nosleep-tui-macos.zip` — the standalone TUI binary
   - `nosleep-tui-app-macos.zip` — the TUI Mac app (`NoSleep-TUI.app`)
   - `nosleep-gui-macos.zip` — the menu bar GUI (`NoSleep-GUI.app`)

## TUI

A terminal UI dashboard for toggling sleep with keyboard shortcuts. The TUI communicates with `nosleep.sh` via the `--json` flag for structured, reliable parsing.

### Build

The easiest way to build the TUI is using `make`:

```bash
make build
```

This compiles a single, self-contained `nosleep-tui` binary at `build/nosleep-tui`. The `cli/nosleep.sh` script is embedded directly from source, so `go build ./cmd/nosleep-tui` from the repo root works too — no generate step needed.

**Prerequisites:** Go 1.24+ (required by `go.mod`). Install via [go.dev/dl](https://go.dev/dl/) or `brew install go`.

### Run

You can run it directly or with make:

```bash
./build/nosleep-tui
# or
make run
```

The sleep setting persists after the TUI exits. If you quit while sleep is still disabled, the TUI prints a reminder: `Sleep is still disabled. Run nosleep off when done.`

`./build/nosleep-tui --version` prints the version without starting the TUI.

### Demo

![NoSleep TUI demo](docs/demo-tui.gif)

### Key Bindings

| Key     | Action                        |
|---------|-------------------------------|
| Space   | Toggle keep-awake             |
| s       | Setup passwordless mode       |
| h       | Open help                     |
| esc     | Close help / Quit             |
| r       | Refresh status                |
| q       | Quit                          |

> **First time?** Press `s` to install the passwordless sudoers rule — otherwise `Space` reports that setup is required instead of toggling.

### TUI Mac App

You can build a `NoSleep-TUI.app` bundle that works like a regular Mac app — double-click to launch, shows up in Spotlight and Launchpad.

```bash
make tui-app
```

This produces `build/NoSleep-TUI.app`. To install, copy it to `/Applications`:

```bash
cp -r build/NoSleep-TUI.app /Applications/
```

> **Per-user install:** If you don't want to copy to the system-wide `/Applications` (which requires admin), you can copy it to `~/Applications` instead — macOS will still pick it up for Launchpad and Spotlight. Create the folder first with `mkdir -p ~/Applications` if it doesn't exist.

The app opens Terminal.app and runs the TUI inside it. The binary is fully self-contained — no external files or repo checkout needed.

**Gatekeeper note:** The bundle is ad-hoc signed, which works on the machine that built it. On other machines, macOS may block the app on first launch. To allow it, run:

```bash
xattr -cr NoSleep-TUI.app
```

## Menu bar GUI

A small SwiftUI menu bar app that talks to the same `nosleep.sh` script. It lives in the menu bar (no Dock icon), so the current sleep state is always visible at a glance: 😴 sleep allowed, ☕ awake, ❓ status unavailable, ⚠️ setup required. Click the icon for a popover with the toggle.

### Demo

![NoSleep GUI demo](docs/demo-gui.gif)

### Build

You need [Xcode](https://developer.apple.com/xcode/) and [XcodeGen](https://github.com/yonaskolb/XcodeGen) (`brew install xcodegen` if you don't have it). macOS 14 or later.

```bash
make gui
```

This produces `build/NoSleep-GUI.app` (kept separate from the TUI's `build/NoSleep-TUI.app`). To install, copy it to `/Applications`:

```bash
cp -r build/NoSleep-GUI.app /Applications/
```

Or open the generated project in Xcode:

```bash
cd NoSleep-GUI
xcodegen generate
open NoSleepGUI.xcodeproj
```

### Run

```bash
make run-gui
```

The app is unsandboxed on purpose — it has to read `/etc/sudoers.d/nosleep` and run `sudo pmset`.

**Gatekeeper note:** The bundle is ad-hoc signed, which works on the machine that built it. On other machines, macOS may block the app on first launch. To allow it, run:

```bash
xattr -cr NoSleep-GUI.app
```

### How to use

1. Click the menu bar icon to open the popover.
2. If you see **Setup Required**, click **Set Up Now** and enter your Mac admin password. That installs the same passwordless sudoers rule as `./cli/nosleep.sh setup`.
3. Use the **Keep awake** switch to turn sleep off and on.
4. Click **Refresh** if you changed the setting from the CLI or TUI and want the popover to catch up. Status also refreshes on its own every few seconds, and the menu bar icon always reflects it.

The orange **Battery drain risk** note appears while your Mac is kept awake — turn the switch off when you are done.

**Quit** is in the popover. If sleep is still disabled when you quit, the app asks first: **Turn off & quit** restores normal sleep and then quits, **Quit anyway** leaves the setting as it is, **Cancel** keeps the app running.
