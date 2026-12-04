# urlshortener — development tasks (standard v11: pillars run fast→slow)
.PHONY: build test test-acceptance test-e2e run compose tidy vet fmt

build: ## build all packages
	go build ./...

test: test-acceptance test-e2e ## run the pillars in order (fast first)

test-acceptance: ## acceptance pillar: public behavior over fakes, no Docker
	go test ./internal/tests/acceptance/ -count=1

test-e2e: ## e2e pillar: full stack over the shared testcontainer Postgres
	go test ./internal/tests/e2e/ -count=1

run: ## run the API locally (needs DATABASE_URL; see .env.example)
	go run ./cmd/api

compose: ## start the local Postgres (dev)
	docker compose up -d

vet:
	go vet ./...

fmt:
	gofmt -w .

tidy:
	go mod tidy
