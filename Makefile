# Define the binary name
BINARY_NAME=cyphercloud
TARGET_KERNELS=darwin linux windows
TARGET_ARCHS=amd64 arm64
VERSION ?= dev
CORE_COVERAGE_MIN ?= 80.0

export BINARY_NAME VERSION TARGET_KERNELS TARGET_ARCHS CORE_COVERAGE_MIN

# Platform-specific logic lives in scripts/<target>.sh (Unix) and scripts/<target>.ps1
# (Windows) -- every target below just picks the right one for $(OS) and runs it. Keeping
# the actual logic in standalone scripts (rather than inline shell/PowerShell blobs here)
# means each one can be read, tested, and linted on its own, and a change to one platform's
# behavior can't accidentally skip the other.
ifeq ($(OS),Windows_NT)
run_script = powershell -NoProfile -ExecutionPolicy Bypass -File scripts/$(1).ps1
else
run_script = sh scripts/$(1).sh
endif

# Define the default make target
all: bt web-test
	@echo "Done!"

# Build then Test
bt: build test

# Define how to build the project
build: web-build
	$(call run_script,build)

build-all-platforms:
	$(call run_script,build-all-platforms)

test:
	@echo "Running tests..."
	go test ./...

core-coverage:
	$(call run_script,core-coverage)

# Define how to clean the build
clean:
	$(call run_script,clean)

coverage:
	$(call run_script,coverage)

web-build:
	$(call run_script,web-build)

web-test:
	$(call run_script,web-test)

web-run: build
	$(call run_script,web-run)

# Define a phony target for the clean command to ensure it always runs
.PHONY: all bt build build-all-platforms test core-coverage clean coverage web-build web-test web-run help
.SILENT: build test core-coverage clean coverage web-build web-test

# Add a help command to list available targets
help:
	@echo "Available commands:"
	@echo "  all                                - Build, run Go tests, and run web tests."
	@echo "  bt                                 - Build then run Go tests."
	@echo "  build                              - Build the web UI, then compile the main binary into dist/."
	@echo "  build-all-platforms                - Build the main binary for every TARGET_KERNELS x TARGET_ARCHS pair."
	@echo "  test                               - Run Go tests."
	@echo "  core-coverage                      - Enforce the pkg/core unit test coverage floor (CORE_COVERAGE_MIN)."
	@echo "  clean                              - Remove build artifacts, caches, and coverage output."
	@echo "  coverage                           - Generate an HTML test coverage report for the whole module."
	@echo "  web-build                          - Build the web UI and embed it into cmd/cyphercloud/web."
	@echo "  web-test                           - Run the web UI's test suite."
	@echo "  web-run                            - Build, then run the web interface."
	@echo "  help                               - Show this message."
