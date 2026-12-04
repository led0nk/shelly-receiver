SRC_ROOT := $(shell git rev-parse --show-toplevel)
TOOLS_BIN_DIR := $(SRC_ROOT)/.tools

### tool versions: single source of truth for local and CI
GOLANGCI_VERSION := v2.15.0
GOLANGCI_URL := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)
# mdatagen cannot be `go install`ed (replace directives in its module, upstream
# bug); it ships as the tool directive in go.mod, run via `go tool`
MDATAGEN_VERSION := v0.166.0

### tool references
GOLANGCI := $(TOOLS_BIN_DIR)/golangci-lint

### tools: pinned go binaries, installed into .tools/ (pattern from benthos-umh Makefile.common)
$(TOOLS_BIN_DIR):
	@mkdir -p $@

$(GOLANGCI): $(TOOLS_BIN_DIR)
	@GOBIN=$(TOOLS_BIN_DIR) go install $(GOLANGCI_URL)

.PHONY: install-tools
install-tools: $(GOLANGCI)

### checks: build, vet, lint, test, and generated-code drift
.PHONY: checks
checks: vet lint test gencheck

.PHONY: test
test:
	go test -race -count=1 ./...

.PHONY: vet
vet:
	go vet ./...

.PHONY: lint
lint: $(GOLANGCI)
	@$(GOLANGCI) run

.PHONY: gencheck
gencheck:
	@go tool mdatagen receiver/shellyreceiver/metadata.yaml
	@git diff --exit-code -- \
		receiver/shellyreceiver/internal/metadata \
		receiver/shellyreceiver/documentation.md \
		receiver/shellyreceiver/config.schema.yaml \
		receiver/shellyreceiver/generated_* > /dev/null \
		|| { echo "generated code is stale: run make gencheck locally and commit the result"; exit 1; }

### print-%: print any make variable, e.g. make print-GOLANGCI_VERSION
print-%:
	@echo '$($*)'

.PHONY: clean
clean:
	@rm -rf $(TOOLS_BIN_DIR)
