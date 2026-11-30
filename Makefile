# AJudge v2. `make build` produces one binary with the frontend embedded.

BIN ?= bin/ajudge

.PHONY: build web dev-api dev-web test vet sqlc

build: web
	go build -tags embedweb -o $(BIN) ./cmd/ajudge

web:
	cd web && npm ci && npm run build

# Development: run both, then open http://localhost:5173
dev-api:
	go run ./cmd/ajudge

dev-web:
	cd web && npm run dev

test:
	go test ./internal/...
	cd web && npx tsc -b

vet:
	go vet ./...
	go vet -tags embedweb ./web ./cmd/...

sqlc:
	sqlc generate
