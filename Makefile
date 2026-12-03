.PHONY: all run theme-editor test race vet fmt check

PORT ?= 8765

run:
	go run ./cmd/player

theme-editor:
	go run ./cmd/theme-editor -port $(PORT)

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

all: check
	go build ./...

check:
	@unformatted=$$(gofmt -l cmd internal) || exit $$?; \
	if [ -n "$$unformatted" ]; then \
		printf '%s\n' 'Go files need formatting:' "$$unformatted" "Run 'make fmt' to format them." >&2; \
		exit 1; \
	fi
	go test ./...
	go test -race ./...
	go vet ./...
