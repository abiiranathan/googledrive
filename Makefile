# Binary name
BIN := googledrive

# =========================
# Git Checks
# =========================

# Ensure we're inside a git repository
GIT_OK := $(shell git rev-parse --is-inside-work-tree 2>/dev/null)
ifeq ($(GIT_OK),)
$(error Not a git repository)
endif

# Fail if repository is dirty (uncommitted changes)
GIT_DIRTY := $(shell git diff-index --quiet HEAD -- 2>/dev/null || echo "dirty")
ifeq ($(GIT_DIRTY),dirty)
$(error Git repository is dirty. Please commit changes.)
endif

# =========================
# Build Metadata
# =========================

VERSION := $(shell git describe --tags --abbrev=0 2>/dev/null || echo "dev")
COMMIT  := $(shell git rev-parse --short HEAD)
DATE    := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

$(info Building $(BIN))
$(info Version: $(VERSION))
$(info Commit:  $(COMMIT))
$(info Date:    $(DATE))

# =========================
# Linker Flags
# =========================

LDFLAGS := -X 'main.Version=$(VERSION)' \
           -X 'main.Commit=$(COMMIT)' \
           -X 'main.BuildDate=$(DATE)' \
           -w -s

# Uncomment for fully static Linux builds (optional)
LDFLAGS += -extldflags=-static

# =========================
# Targets
# =========================

.PHONY: build
build:
	@echo "→ Building binary..."
	@go build -ldflags="$(LDFLAGS)" -o $(BIN) main.go
	@echo "✔ Build complete: $(BIN)"

.PHONY: clean
clean:
	@echo "→ Cleaning..."
	@rm -f $(BIN)
	@echo "✔ Clean complete"

# Run locally
.PHONY: run
run: build
	@./$(BIN)

# Print version info without running binary
.PHONY: version
version:
	@echo "Version: $(VERSION)"
	@echo "Commit:  $(COMMIT)"
	@echo "Built:   $(DATE)"