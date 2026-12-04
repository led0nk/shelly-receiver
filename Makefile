SRC_ROOT := $(shell git rev-parse --show-toplevel)
TOOLS_BIN_DIR := $(SRC_ROOT)/.tools

### tool versions: single source of truth for local and CI
GOLANGCI_VERSION := v2.15.0
GOLANGCI_URL := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)
# mdatagen cannot be `go install`ed (replace directives in its module, upstream
# bug); it ships as the tool directive in go.mod, run via `go tool`
MDATAGEN_VERSION := v0.166.0
OCB_VERSION := v0.166.0
OCB_URL := https://github.com/open-telemetry/opentelemetry-collector-releases/releases/download/cmd%2Fbuilder%2F$(OCB_VERSION)/ocb_$(OCB_VERSION:v%=%)_linux_amd64
OCB_SHA256 := 3f36e7dd204fd2c541cf1ef67babbb75d40a7bb8236223596717d0a9bcf364b8

### tool references
GOLANGCI := $(TOOLS_BIN_DIR)/golangci-lint
OCB := $(TOOLS_BIN_DIR)/ocb

### tools: pinned go binaries, installed into .tools/ (pattern from benthos-umh Makefile.common)
$(TOOLS_BIN_DIR):
	@mkdir -p $@

$(GOLANGCI): $(TOOLS_BIN_DIR)
	@GOBIN=$(TOOLS_BIN_DIR) go install $(GOLANGCI_URL)

$(OCB): $(TOOLS_BIN_DIR)
	@mkdir -p $(TOOLS_BIN_DIR)/ocb-dl && \
	curl -sSfL -o $(TOOLS_BIN_DIR)/ocb-dl/ocb $(OCB_URL) && \
	echo "$(OCB_SHA256)  $(TOOLS_BIN_DIR)/ocb-dl/ocb" | sha256sum -c - && \
	mv $(TOOLS_BIN_DIR)/ocb-dl/ocb $(OCB) && \
	chmod +x $(OCB) && \
	rmdir $(TOOLS_BIN_DIR)/ocb-dl

.PHONY: install-tools
install-tools: $(GOLANGCI) $(OCB)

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
	@rm -rf .gencheck
	@cp -a receiver/shellyreceiver .gencheck
	@go tool mdatagen receiver/shellyreceiver/metadata.yaml
	@diff -ru .gencheck receiver/shellyreceiver > /dev/null \
		|| { echo "generated code is stale: run make gencheck locally and commit the result"; exit 1; }
	@rm -rf .gencheck

### print-%: print any make variable, e.g. make print-GOLANGCI_VERSION
print-%:
	@echo '$($*)'

.PHONY: clean
clean:
	@rm -rf $(TOOLS_BIN_DIR)

### build-dist: generate and compile the custom collector binary via ocb
.PHONY: build-dist
build-dist: $(OCB)
	@$(OCB) --config builder-config.yaml

### docker-build: build the image, the Makefile feeds ocb version/checksum in
.PHONY: docker-build
docker-build:
	@docker build \
		--build-arg OCB_VERSION=$(OCB_VERSION:v%=%) \
		--build-arg OCB_SHA256=$(OCB_SHA256) \
		-t ghcr.io/led0nk/shelly-receiver/otelcol-shelly:dev .
