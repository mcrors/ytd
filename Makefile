# Define the app name and build directory
APP_NAME = ytd
BUILD_DIR = bin
MAIN_PKG = ./cmd/ytd

.PHONY: run dev build dev-up dev-down dev-logs prod-up prod-down docker fmt lint vet unit-test integration-test e2e-test

run:
	go run $(MAIN_PKG)

# Templates are re-parsed from disk per request, so must run from the repo root.
dev:
	YTD_DEV=true go run $(MAIN_PKG)

build:
	go build -o $(BUILD_DIR)/$(APP_NAME) $(MAIN_PKG)

# Manual testing container: real yt-dlp, templates and static files read from
# disk so edits appear on refresh without a rebuild.
dev-up:
	docker compose -f docker-compose.dev.yaml up --build

dev-down:
	docker compose -f docker-compose.dev.yaml down

dev-logs:
	docker compose -f docker-compose.dev.yaml logs -f

# The distroless image that deploys to k3s, run locally.
prod-up:
	docker compose -f docker-compose.yaml up --build

prod-down:
	docker compose -f docker-compose.yaml down

docker:
	docker build --target runtime -t $(APP_NAME):latest .

fmt:
	go fmt ./...

vet:
	go vet ./...

lint:
	golangci-lint run

unit-test:
	go test ./... -v -cover -short=true

integration-test:
	go test ./... -v -cover

e2e-test:
	docker compose -f docker-compose.test.yaml up --build --exit-code-from test; \
	EXIT=$$?; \
	docker compose -f docker-compose.test.yaml down -v; \
	exit $$EXIT
