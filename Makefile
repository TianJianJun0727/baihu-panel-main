# Variables
BINARY=bin/baihu
export CGO_ENABLED ?= 0
GOBUILD=go build -trimpath -buildvcs=false -mod=readonly
GOCLEAN=go clean
GOGET=go get
GOMOD=go mod
VERSION=$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
BUILD_TIME=$(shell date '+%Y/%m/%d %H:%M:%S')
PKG_CONST=github.com/engigu/baihu-panel/internal/constant
BASE_LDFLAGS=-s -w
COMMON_VERSION_FLAGS=-X '$(PKG_CONST).Version=$(VERSION)' -X '$(PKG_CONST).BuildTime=$(BUILD_TIME)'

LDFLAGS=-ldflags="$(BASE_LDFLAGS) $(COMMON_VERSION_FLAGS)"

TAGS_WEB=-tags web

DEV_UID ?= $(shell id -u 2>/dev/null || echo 1000)
DEV_GID ?= $(shell id -g 2>/dev/null || echo 1000)
export DEV_UID
export DEV_GID

# Default target
all: build

.PHONY: build build-web release release-binary build-all
web/node_modules/.installed: web/package.json web/package-lock.json
	cd web && npm ci
	@touch $@

build-web: web/node_modules/.installed
	cd web && npm run build

release: build-web
	@mkdir -p bin
	rm -rf internal/static/dist
	cp -r web/dist internal/static/dist
	$(GOBUILD) $(LDFLAGS) $(TAGS_WEB) -o $(BINARY) main.go

release-binary: export VITE_RELEASE_OPTIMIZE=true
release-binary build-all: release


# Build the application (requires frontend to be built first)
build:
	@mkdir -p bin
	$(GOBUILD) $(LDFLAGS) -o $(BINARY) main.go

# Clean built files
clean:
	$(GOCLEAN)
	rm -rf bin/
	rm -rf internal/static/dist
	rm -rf web/dist

# Clean everything: local artifacts and Docker development environment (including volumes)
clean-all: clean docker-dev-clean
	rm -rf web/node_modules
	@echo "All local artifacts and Docker dev caches have been completely wiped."

# Run the application
run:
	@mkdir -p bin
	$(GOBUILD) -o $(BINARY) main.go
	./$(BINARY) server

# Development run with hot reload (both frontend and backend)
dev: web/node_modules/.installed
	@command -v concurrently > /dev/null 2>&1 || npm install -g concurrently
	@mkdir -p envs web/node_modules
	concurrently --kill-others \
		"go tool air" \
		"cd web && npm run dev"


# Install dependencies
deps:
	$(GOMOD) tidy

# Generate swagger documentation
swag:
	@mkdir -p docs/public
	go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g main.go -o ./docs/public --ot json,yaml --exclude ./data,./web,./docs

docs/node_modules/.installed: docs/package.json docs/package-lock.json
	cd docs && npm ci
	@touch $@

docs-dev: docs/node_modules/.installed
	cd docs && npm run docs:dev

docs-build: docs/node_modules/.installed
	cd docs && npm run docs:build

# Docker build
docker-build:
	docker build -t baihu:dev -f docker/Dockerfile .

# Docker run
docker-run:
	docker run -p 8052:8052 baihu:dev

# Docker compose up
docker-up:
	docker compose up -d

# Docker compose down
docker-down:
	docker compose down

# Start isolated Docker dev environment (foreground with logs, Ctrl+C to stop)
docker-dev:
	@mkdir -p envs web/node_modules
	docker compose -f docker-compose.dev.yml up --build

# Start isolated Docker dev environment (background)
docker-dev-d:
	docker compose -f docker-compose.dev.yml up -d --build

# Stop Docker dev environment (preserves cached volumes for fast restart)
docker-dev-down:
	docker compose -f docker-compose.dev.yml down

# Stop and completely clean Docker dev environment (removes all cached volumes)
# Use this if your environment is broken or you want a fresh start
docker-dev-clean:
	docker compose -f docker-compose.dev.yml down -v

# Help
help:
	@echo "Available targets:"
	@echo "  all              - Build backend only (default)"
	@echo "  build            - Build backend binary (no UI embedded)"
	@echo "  release          - Build full release binary (with UI embedded)"
	@echo "  build-web        - Build frontend assets only"
	@echo "  clean            - Clean built files"
	@echo "  clean-all        - Clean local files and Docker dev environment (including volumes)"
	@echo "  run              - Run the application locally"
	@echo "  dev              - Run local development with hot reload"
	@echo "  deps             - Install Go dependencies"
	@echo "  docker-build     - Build production Docker image"
	@echo "  docker-run       - Run production Docker container"
	@echo "  docker-up        - Start production Docker Compose stack"
	@echo "  docker-down      - Stop production Docker Compose stack"
	@echo "  docker-dev       - Start isolated Docker dev environment (foreground)"
	@echo "  docker-dev-d     - Start isolated Docker dev environment (background)"
	@echo "  docker-dev-down  - Stop Docker dev environment (keep caches)"
	@echo "  docker-dev-clean - Stop and clean Docker dev environment (remove caches)"
	@echo "  swag             - Generate swagger documentation and sync with docs"
	@echo "  docs-dev         - Run documentation development server"
	@echo "  docs-build       - Build documentation"
	@echo "  help             - Show this help message"
