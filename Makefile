.PHONY: build clean run tui-app gui run-gui release test

TUI_BIN = build/nosleep-tui
TUI_APP_BUNDLE = NoSleep-TUI.app
TUI_APP_DIR = build/$(TUI_APP_BUNDLE)
TUI_APP_EXEC = NoSleep-TUI
TUI_DIR = NoSleep-TUI

GUI_DIR = NoSleep-GUI
GUI_DERIVED = $(GUI_DIR)/DerivedData
GUI_APP = $(GUI_DERIVED)/Build/Products/Release/NoSleep.app
GUI_BUNDLE = build/NoSleep-GUI.app

# Single source of truth for the version: the latest git tag (e.g. v1.1.1).
VERSION ?= $(shell git describe --tags --always)
# Plists and Xcode want the bare number without the tag's "v" prefix.
VERSION_NUM = $(patsubst v%,%,$(VERSION))

# Default target
all: build

build:
	@echo "==> Building nosleep-tui..."
	@mkdir -p build
	@go build -ldflags "-X main.version=$(VERSION)" -o "$(TUI_BIN)" ./cmd/nosleep-tui
	@echo "==> Build complete: $(TUI_BIN)"

test:
	@echo "==> Testing nosleep-tui..."
	@go vet ./...
	@go test ./...
	@echo "==> Testing nosleep.sh (pmset/sudo stubbed on PATH)..."
	@bash cli/tests/nosleep_test.sh
	@echo "==> Testing NoSleep GUI..."
	@command -v xcodegen >/dev/null 2>&1 || { echo "Error: xcodegen is required. Install with: brew install xcodegen"; exit 1; }
	@cd $(GUI_DIR) && xcodegen generate
	@xcodebuild test -scheme NoSleepGUI -project $(GUI_DIR)/NoSleepGUI.xcodeproj -derivedDataPath $(GUI_DERIVED) -destination 'platform=macOS'
	@echo "==> All tests passed"

clean:
	@echo "==> Cleaning up..."
	@rm -f cmd/nosleep-tui/nosleep-tui
	@rm -rf build/
	@rm -rf $(GUI_DERIVED)
	@rm -rf $(GUI_DIR)/NoSleepGUI.xcodeproj
	@echo "==> Clean complete"

run: build
	@echo "==> Running nosleep-tui..."
	@./$(TUI_BIN)

tui-app: build
	@echo "==> Building $(TUI_APP_BUNDLE)..."
	@mkdir -p $(TUI_APP_DIR)/Contents/MacOS
	@mkdir -p $(TUI_APP_DIR)/Contents/Resources
	@cp $(TUI_DIR)/Info.plist $(TUI_APP_DIR)/Contents/Info.plist
	@plutil -replace CFBundleShortVersionString -string "$(VERSION_NUM)" $(TUI_APP_DIR)/Contents/Info.plist
	@printf 'APPL????' > $(TUI_APP_DIR)/Contents/PkgInfo
	@cp $(TUI_DIR)/launcher.sh $(TUI_APP_DIR)/Contents/MacOS/$(TUI_APP_EXEC)
	@chmod +x $(TUI_APP_DIR)/Contents/MacOS/$(TUI_APP_EXEC)
	@cp $(TUI_BIN) $(TUI_APP_DIR)/Contents/Resources/nosleep-tui
	@chmod +x $(TUI_APP_DIR)/Contents/Resources/nosleep-tui
	@if [ -f $(TUI_DIR)/AppIcon.icns ]; then cp $(TUI_DIR)/AppIcon.icns $(TUI_APP_DIR)/Contents/Resources/AppIcon.icns; fi
	@codesign --force --deep --sign - $(TUI_APP_DIR)
	@echo "==> App bundle: $(TUI_APP_DIR)"
	@echo "==> Copy to /Applications:  cp -r $(TUI_APP_DIR) /Applications/"

gui:
	@echo "==> Generating NoSleep GUI Xcode project..."
	@command -v xcodegen >/dev/null 2>&1 || { echo "Error: xcodegen is required. Install with: brew install xcodegen"; exit 1; }
	@cd $(GUI_DIR) && xcodegen generate
	@echo "==> Building NoSleep GUI..."
	@xcodebuild -scheme NoSleepGUI -configuration Release -project $(GUI_DIR)/NoSleepGUI.xcodeproj -derivedDataPath $(GUI_DERIVED) -destination 'platform=macOS' MARKETING_VERSION=$(VERSION_NUM)
	@rm -rf $(GUI_BUNDLE)
	@mkdir -p build
	@ditto "$(GUI_APP)" "$(GUI_BUNDLE)"
	@codesign --force --deep --sign - --entitlements $(GUI_DIR)/NoSleep-GUI.entitlements "$(GUI_BUNDLE)"
	@echo "==> App bundle: $(GUI_BUNDLE)"
	@echo "==> Copy to /Applications:  cp -r $(GUI_BUNDLE) /Applications/"

run-gui: gui
	@echo "==> Opening NoSleep GUI..."
	@open "$(GUI_BUNDLE)"

release: clean tui-app gui
	@echo "==> Release build complete"
	@echo "==> TUI binary: $(TUI_BIN)"
	@echo "==> TUI app:    $(TUI_APP_DIR)"
	@echo "==> GUI app:    $(GUI_BUNDLE)"
