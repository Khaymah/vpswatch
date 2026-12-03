VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
GOFLAGS := -trimpath
BIN     := bin

export CGO_ENABLED := 0

.PHONY: all build build-linux dist ui ui-dev ui-test test lint fmt vet clean

all: lint test build

build:
	go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(BIN)/ ./cmd/...

# Builds the SPA into internal/web/dist, which Go embeds; run it before `make build` to ship the UI.
ui:
	cd ui && if [ -f bun.lock ]; then bun install --frozen-lockfile; else bun install; fi && bun run build

ui-dev:
	cd ui && bun run dev

ui-test:
	cd ui && bun run typecheck && bun run test

# The agent only runs on Linux; this is the artifact to scp to a server.
build-linux:
	GOOS=linux GOARCH=amd64 go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(BIN)/linux-amd64/ ./cmd/...
	GOOS=linux GOARCH=arm64 go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(BIN)/linux-arm64/ ./cmd/...

dist: ui
	sh scripts/dist.sh $(VERSION)

# -race needs cgo, so it is enabled for tests only.
test:
	CGO_ENABLED=1 go test -race -count=1 ./...

lint:
	golangci-lint run ./...

fmt:
	golangci-lint fmt ./...

vet:
	go vet ./...

clean:
	rm -rf $(BIN) dist coverage.out
