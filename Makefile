PACKAGE_NAME = container-ctl
VERSION = $(shell cat VERSION)
BINARY = container-ctl

.PHONY: all clean clean-all build check test test-race lint vuln fmt run help version version-patch version-minor version-major update-changelog release release-check release-tag release-patch release-minor release-major snapshot

STRICT ?= 0

all: build

# Show the current version.
version:
	@echo "Current version: $(VERSION)"

# Increment the version: patch for fixes, minor for features, major for breaking changes.
version-patch:
	$(eval NEW_VERSION=$(shell echo $(VERSION) | awk -F. '{print $$1"."$$2"."$$3+1}'))
	@echo $(NEW_VERSION) > VERSION
	@echo "Version bumped to $(NEW_VERSION)"

version-minor:
	$(eval NEW_VERSION=$(shell echo $(VERSION) | awk -F. '{print $$1"."$$2+1".0"}'))
	@echo $(NEW_VERSION) > VERSION
	@echo "Version bumped to $(NEW_VERSION)"

version-major:
	$(eval NEW_VERSION=$(shell echo $(VERSION) | awk -F. '{print $$1+1".0.0"}'))
	@echo $(NEW_VERSION) > VERSION
	@echo "Version bumped to $(NEW_VERSION)"

# Run tests.
test:
	@echo "Running Go tests..."
	go test -v ./...

# Run tests with the race detector (matches CI).
test-race:
	@echo "Running Go tests with race detector..."
	go test -count=1 -race ./...

# Format Go source code.
fmt:
	@echo "Formatting Go source code..."
	gofmt -w -s .

# Run style and quality checks (gofmt, go vet, and revive / golangci-lint when installed).
lint:
	@echo "Running code style and quality checks..."
	@DIFF=$$(gofmt -l .); if [ -n "$$DIFF" ]; then \
		echo "Files need formatting (run 'make fmt'):"; \
		echo "$$DIFF"; \
		exit 1; \
	fi
	go vet ./...
	@GOPATH_BIN="$$(go env GOPATH)/bin"; \
	SKIPPED=""; \
	if command -v revive >/dev/null 2>&1; then \
		revive -config revive.toml ./... || exit 1; \
	elif [ -x "$$GOPATH_BIN/revive" ]; then \
		"$$GOPATH_BIN/revive" -config revive.toml ./... || exit 1; \
	else \
		echo "[SKIP] revive not found (install: go install github.com/mgechev/revive@v1.18.0)"; \
		if [ "$(STRICT)" = "1" ]; then exit 1; fi; \
		SKIPPED="$$SKIPPED revive"; \
	fi; \
	if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run || exit 1; \
	elif [ -x "$$GOPATH_BIN/golangci-lint" ]; then \
		"$$GOPATH_BIN/golangci-lint" run || exit 1; \
	else \
		echo "[SKIP] golangci-lint not found (see .golangci.yml; install: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest)"; \
		if [ "$(STRICT)" = "1" ]; then exit 1; fi; \
		SKIPPED="$$SKIPPED golangci-lint"; \
	fi; \
	if [ -n "$$SKIPPED" ]; then \
		echo "Core lint checks (gofmt, go vet) passed; skipped optional tools:$$SKIPPED"; \
	else \
		echo "All lint checks passed (gofmt, go vet, revive, golangci-lint)."; \
	fi

# Run vulnerability scan if govulncheck is installed.
vuln:
	@GOPATH_BIN="$$(go env GOPATH)/bin"; \
	if command -v govulncheck >/dev/null 2>&1; then \
		govulncheck ./...; \
	elif [ -x "$$GOPATH_BIN/govulncheck" ]; then \
		"$$GOPATH_BIN/govulncheck" ./...; \
	else \
		echo "[SKIP] govulncheck not found (install: go install golang.org/x/vuln/cmd/govulncheck@latest)"; \
		if [ "$(STRICT)" = "1" ]; then exit 1; fi; \
	fi

# Run full local CI verification gate (module verify, lint, race tests, and govulncheck if installed).
check:
	go mod verify
	$(MAKE) lint STRICT=$(STRICT)
	$(MAKE) test-race
	$(MAKE) vuln STRICT=$(STRICT)

# Build the standalone Go binary.
build:
	@echo "Building $(BINARY) v$(VERSION)..."
	CGO_ENABLED=0 go build -ldflags="-s -w -X main.version=v$(VERSION)" -o $(BINARY) ./cmd/container-ctl
	@echo "Build complete: ./$(BINARY)"

# Run the application locally.
run:
	@echo "Running $(BINARY)..."
	go run ./cmd/container-ctl

# Update the changelog.
update-changelog:
	@echo "Updating debian/changelog with version $(VERSION)"
	@chmod +x update-changelog.sh
	@./update-changelog.sh

# Remove build artifacts.
clean:
	@echo "Cleaning build artifacts..."
	rm -f $(BINARY)
	rm -rf dist bin deb_pkg_*
	@echo "Clean complete"

clean-all: clean
	@echo "Clean-all complete"

# Check release readiness.
release-check:
	@if [ -n "$$(git status --porcelain)" ]; then \
		echo "Error: Uncommitted changes exist. Commit or stash them before releasing."; \
		git status --short; \
		exit 1; \
	fi
	@CUR_VER=$$(cat VERSION); \
	if git show-ref --verify --quiet "refs/tags/v$${CUR_VER}"; then \
		echo "Error: Tag v$${CUR_VER} already exists."; exit 1; \
	fi; \
	echo "Working tree is clean. Ready for release v$${CUR_VER}."

# Create the release tag.
release-tag: release-check
	@CUR_VER=$$(cat VERSION); \
	echo "Creating git tag v$${CUR_VER}..."; \
	git tag -a "v$${CUR_VER}" -m "Release v$${CUR_VER}"; \
	echo "Tag v$${CUR_VER} successfully created!"; \
	echo ""; \
	echo "To publish the release and automatically build Linux binaries & .deb packages:"; \
	echo "  git push origin main --tags"

# Release the current version.
release: release-tag

# Release with a patch version increment.
release-patch: version-patch update-changelog
	@git add VERSION debian/changelog
	@git commit -m "Bump version to $$(cat VERSION)"
	@$(MAKE) release-tag

# Release with a minor version increment.
release-minor: version-minor update-changelog
	@git add VERSION debian/changelog
	@git commit -m "Bump version to $$(cat VERSION)"
	@$(MAKE) release-tag

# Release with a major version increment.
release-major: version-major update-changelog
	@git add VERSION debian/changelog
	@git commit -m "Bump version to $$(cat VERSION)"
	@$(MAKE) release-tag

# Test build with GoReleaser locally (creates snapshot in dist/).
snapshot:
	@if command -v goreleaser >/dev/null 2>&1; then \
		goreleaser release --snapshot --clean --skip=publish --skip=docker; \
	elif [ -f "$$(go env GOPATH)/bin/goreleaser" ]; then \
		$$(go env GOPATH)/bin/goreleaser release --snapshot --clean --skip=publish --skip=docker; \
	else \
		echo "goreleaser not found, run: go install github.com/goreleaser/goreleaser/v2@latest"; \
	fi

# Show help.
help:
	@echo "Available commands:"
	@echo "  make version         - Show current version"
	@echo "  make test            - Run Go unit tests"
	@echo "  make test-race       - Run Go tests with race detector (-race)"
	@echo "  make fmt             - Format Go source files (gofmt -w -s)"
	@echo "  make lint            - Run gofmt, go vet, and revive/golangci-lint if installed (STRICT=1 fails if missing)"
	@echo "  make vuln            - Run govulncheck if installed (STRICT=1 fails if missing)"
	@echo "  make check           - Run go mod verify, lint, test-race, and vuln"
	@echo "  make build           - Build standalone Go binary (CGO_ENABLED=0)"
	@echo "  make run             - Run the application locally via go run"
	@echo "  make snapshot        - Build local snapshot release across all targets with GoReleaser"
	@echo "  make release         - Create release tag for current version v$(VERSION)"
	@echo "  make release-patch   - Bump patch version and create release tag"
	@echo "  make release-minor   - Bump minor version and create release tag"
	@echo "  make release-major   - Bump major version and create release tag"
	@echo "  make clean           - Clean build artifacts"
