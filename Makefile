SHELL := /bin/sh

APP              := equipment
BIN_DIR          := bin
BINARY           := $(BIN_DIR)/$(APP)
GO               ?= go
GOFLAGS          ?=
CGO_ENABLED      ?= 1
IMAGE            ?= equipment
TAG              ?= latest
HOST_PORT        ?= 8080
DATA_VOLUME      ?= equipment-data
GO_VERSION       ?= 1.27
DEBIAN_VERSION   ?= bookworm
DOCKER           ?= docker

GO_FILES := $(shell find . -type f -name '*.go' -not -path './vendor/*')

.DEFAULT_GOAL := build

.PHONY: build run test test-race vet fmt fmt-check check clean \
	docker-build docker-run help

build:
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=$(CGO_ENABLED) $(GO) build $(GOFLAGS) \
		-trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/server

run:
	CGO_ENABLED=$(CGO_ENABLED) $(GO) run ./cmd/server

test:
	$(GO) test ./...

test-race:
	CGO_ENABLED=$(CGO_ENABLED) $(GO) test -race ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w $(GO_FILES)

fmt-check:
	@files="$$(gofmt -l $(GO_FILES))"; \
	if [ -n "$$files" ]; then \
		printf 'Файлы требуют gofmt:\n%s\n' "$$files"; \
		exit 1; \
	fi

check: fmt-check vet test

clean:
	$(RM) $(BINARY)
	@rmdir $(BIN_DIR) 2>/dev/null || true

docker-build:
	$(DOCKER) build \
		--build-arg GO_VERSION=$(GO_VERSION) \
		--build-arg DEBIAN_VERSION=$(DEBIAN_VERSION) \
		--tag $(IMAGE):$(TAG) .

docker-run: docker-build
	$(DOCKER) run --rm \
		--name $(APP) \
		--publish $(HOST_PORT):8080 \
		--volume $(DATA_VOLUME):/app/data \
		$(IMAGE):$(TAG)

help:
	@printf '%s\n' \
		'Доступные цели:' \
		'  make build         собрать bin/equipment' \
		'  make run           запустить приложение' \
		'  make test          запустить тесты' \
		'  make test-race     запустить тесты с race detector' \
		'  make vet           запустить go vet' \
		'  make fmt           отформатировать Go-файлы' \
		'  make check         проверить форматирование, код и тесты' \
		'  make clean         удалить собранный бинарный файл' \
		'  make docker-build  собрать Docker-образ' \
		'  make docker-run    собрать и запустить Docker-контейнер'
