# The four targets every plugin answers, whatever it is made of: a backend in Go, a frontend built
# by Vite, or both.
NAME := $(notdir $(patsubst %/,%,$(CURDIR)))
EXE ?=
ifeq ($(OS),Windows_NT)
EXE := .exe
endif

.PHONY: build lint test clean

# A plugin with files of the numen_debug tag has them vetted, linted and tested as well.
HAS_DEBUG := $(shell grep -rqs --include='*.go' '^//go:build numen_debug' backend && echo yes)

build:
	@if [ -d backend ]; then mkdir -p bin && go build -ldflags="-s -w" -o bin/$(NAME)$(EXE) ./backend; fi
	@if [ -f package.json ]; then npm run build; fi

lint:
	@if [ -f go.mod ]; then go vet ./... && golangci-lint run --allow-parallel-runners ./... && golangci-lint run --allow-parallel-runners -c .golangci-structure.yml ./... && $(if $(HAS_DEBUG),go vet -tags numen_debug ./... && golangci-lint run --allow-parallel-runners --build-tags numen_debug ./...,true); fi
	@if [ -f go.mod ]; then GOOS=windows go vet ./... && GOOS=windows golangci-lint run --allow-parallel-runners ./... && GOOS=windows golangci-lint run --allow-parallel-runners -c .golangci-structure.yml ./...; fi
	@if [ -f package.json ]; then npm run lint && npm run typecheck; fi

test:
	-@if [ -f go.mod ]; then go test ./... && $(if $(HAS_DEBUG),go test -tags numen_debug ./...,true); fi
	@if [ -f package.json ]; then npm test; fi

clean:
	rm -rf bin dist
