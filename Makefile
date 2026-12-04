SRC_ROOT := $(shell git rev-parse --show-toplevel)
TOOLS_BIN_DIR := $(SRC_ROOT)/.tools

# tools (golangci-lint, govulncheck, mdatagen, ocb) ship as `tool` directives
# in go.mod and run via `go tool <name>`; versions and checksums are pinned by
# go.sum, renovate bumps them like any other go module

### checks: vet, lint, test, generated-code drift, toolchain vulnerabilities
.PHONY: checks
checks: vet lint test gencheck vulncheck

.PHONY: test
test:
	go test -race -count=1 ./...

.PHONY: vet
vet:
	go vet ./...

.PHONY: lint
lint:
	@go tool golangci-lint run

.PHONY: vulncheck
vulncheck:
	@go tool govulncheck ./...

.PHONY: gencheck
gencheck:
	@rm -rf .gencheck
	@cp -a receiver/shellyreceiver .gencheck
	@go tool mdatagen receiver/shellyreceiver/metadata.yaml
	@diff -ru .gencheck receiver/shellyreceiver > /dev/null \
		|| { echo "generated code is stale: run make gencheck locally and commit the result"; exit 1; }
	@rm -rf .gencheck

### build-dist: generate and compile the custom collector binary via ocb
.PHONY: build-dist
build-dist:
	@go tool builder --config builder-config.yaml

### docker-build: build the image with the go.mod-pinned ocb
.PHONY: docker-build
docker-build:
	@docker build -t ghcr.io/led0nk/shelly-receiver/otelcol-shelly:dev .

### print-%: print any make variable, e.g. make print-OCB_VERSION
print-%:
	@echo '$($*)'

.PHONY: clean
clean:
	@rm -rf $(TOOLS_BIN_DIR)
