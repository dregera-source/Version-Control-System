# Все цели — обёртки над командами go: на Windows без make их можно запускать напрямую.

GO      ?= go
# Детектору гонок нужен компилятор C; на Windows без него: make check RACE=
RACE    ?= -race
VERSION ?= 0.0.0-dev
LDFLAGS := -s -w -X platform.example/platform/internal/version.Version=$(VERSION)
BINS    := platformd platform-agent platformctl
ARCHES  := amd64 arm64

.PHONY: all check generate check-generated vet archlint test build clean

all: check build

## check: всё, что проверяет CI
check: check-generated vet archlint test

## generate: код из api/openapi/*.yaml
generate:
	$(GO) generate ./...

## check-generated: сгенерированный код совпадает со спецификациями
check-generated: generate
	git diff --exit-code -- '*.gen.go'

vet:
	$(GO) vet ./...

## archlint: границы модулей (ADR-001)
archlint:
	$(GO) run ./tools/archlint

test:
	$(GO) test $(RACE) ./...

## build: статические бинарники linux/amd64 и linux/arm64 в bin/
build:
	@for arch in $(ARCHES); do for bin in $(BINS); do \
		echo "bin/linux-$$arch/$$bin"; \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/linux-$$arch/$$bin ./cmd/$$bin || exit 1; \
	done; done

clean:
	rm -rf bin
