MODULE   := github.com/virtiofsd/go-virtiofsd
BIN_DIR  := bin
EXAMPLES := $(BIN_DIR)/memfs $(BIN_DIR)/hello $(BIN_DIR)/passthrough

GO       := go
GOFLAGS  ?=
LDFLAGS  ?= -s -w

.PHONY: all examples test vet fmt lint clean help

all: examples

examples: $(EXAMPLES)

$(BIN_DIR)/memfs:
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $@ ./example/memfs

$(BIN_DIR)/hello:
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $@ ./example/hello

$(BIN_DIR)/passthrough:
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $@ ./example/passthrough

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -s -w .

lint: vet
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not installed, skipping"; \
	fi

clean:
	rm -rf $(BIN_DIR)
	$(GO) clean

help:
	@echo "Targets:"
	@echo "  all         - Build all examples (default)"
	@echo "  examples    - Build example binaries (memfs, hello, passthrough)"
	@echo "  test        - Run tests"
	@echo "  vet         - Run go vet"
	@echo "  fmt         - Format source code"
	@echo "  lint        - Run linters (requires golangci-lint)"
	@echo "  clean       - Remove build artifacts"
	@echo "  help        - Show this help"
