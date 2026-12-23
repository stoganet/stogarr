.PHONY: vet test lint build vuln run tidy definitions definitions-report

GO ?= go
GOVULNCHECK_VERSION ?= v1.9.0
JACKETT_VERSION ?= v0.25.232
DEFINITIONS_DIR := .cache/jackett-$(JACKETT_VERSION)
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

vet:
	$(GO) vet ./...

test:
	$(GO) test -race -count=1 ./...

lint:
	golangci-lint run

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o dist/stogarr ./cmd/stogarr

vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

run:
	mkdir -p data
	DATA_DIR=$${DATA_DIR:-$(CURDIR)/data} $(GO) run ./cmd/stogarr

tidy:
	$(GO) mod tidy

definitions: $(DEFINITIONS_DIR)

$(DEFINITIONS_DIR):
	rm -rf $@.tmp $@.new
	git -c advice.detachedHead=false clone -q --depth 1 --branch $(JACKETT_VERSION) --filter=blob:none --sparse https://github.com/Jackett/Jackett.git $@.tmp
	git -C $@.tmp sparse-checkout set src/Jackett.Common/Definitions
	mkdir $@.new
	cp $@.tmp/src/Jackett.Common/Definitions/*.yml $@.tmp/LICENSE $@.new/
	mv $@.new $@
	rm -rf $@.tmp

definitions-report: definitions
	STOGARR_DEFINITIONS_DIR="$(CURDIR)/$(DEFINITIONS_DIR)" $(GO) test -count=1 -run TestJackettDefinitions -v ./cardigann
