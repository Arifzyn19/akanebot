GO      ?= go
LDFLAGS := -s -w \
	-X github.com/akane-bot/akane/internal/version.Version=dev

.PHONY: build run test test-integration vet fmt fmt-check tidy check clean race vuln

build:
	$(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/akane-server ./cmd/server
	$(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/akane ./cmd/akane

run:
	$(GO) run ./cmd/server

test:
	$(GO) test ./...

# Requires AKANE_TEST_DATABASE_URL, e.g. postgres://akane:akane@127.0.0.1:5432/akane_test?sslmode=disable
test-integration:
	@test -n "$$AKANE_TEST_DATABASE_URL" || { echo "AKANE_TEST_DATABASE_URL is required"; exit 1; }
	$(GO) test -count=1 ./...

vet:
	$(GO) vet ./...

# Race detector on the full suite (requires AKANE_TEST_DATABASE_URL for
# integration tests; those skip without it).
race:
	$(GO) test -race -count=1 ./...

# Dependency vulnerability scan (fetches the latest govulncheck).
vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./...

fmt:
	gofmt -w .

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

tidy:
	$(GO) mod tidy

# Required gate: formatting, static analysis, tests.
check: fmt-check vet test

clean:
	rm -rf bin
