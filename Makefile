# Go is not required on the host: build/vet/unit run inside a golang:1.22
# container; the full acceptance suite is driven by scripts/run-tests.sh via
# docker compose.
GOIMG := golang:1.22
ROOT  := $(shell pwd)
DOCKERGO := docker run --rm -v $(ROOT):/src -w /src $(GOIMG)

.PHONY: build vet fmt-check unit test

## build: compile all packages (in-container).
build:
	$(DOCKERGO) go build ./...

## vet: static analysis (in-container), including the integration-tagged tests.
vet:
	$(DOCKERGO) go vet -tags integration ./...

## fmt-check: fail if any file is not gofmt-clean.
fmt-check:
	@out=$$($(DOCKERGO) gofmt -l .); \
	if [ -n "$$out" ]; then echo "gofmt needed on:"; echo "$$out"; exit 1; fi

## unit: pure unit tests only (no stack).
unit:
	$(DOCKERGO) go test ./internal/code/... ./internal/dsn/...

## test: full acceptance suite — brings the compose stack up and runs every scenario.
test:
	bash scripts/run-tests.sh
