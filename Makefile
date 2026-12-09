.PHONY: fmt lint test up infra down reset logs ps run-distributor run-manufacturer run-poller run-backend run-ui

fmt:
	gofmt -w .

lint:
	go vet ./...

test:
	go test -race ./...

up:
	docker compose up -d --build

infra:
	docker compose up -d mysql kafka-1 kafka-2 kafka-3 kafka-init kafka-ui

down:
	docker compose down

reset:
	docker compose down -v

logs:
	docker compose logs -f

ps:
	docker compose ps

run-distributor:
	go run ./cmd/distributor

run-manufacturer:
	go run ./cmd/manufacturer

run-poller:
	go run ./cmd/poller

run-backend:
	go run ./cmd/backend

run-ui:
	cd ui && npm install && npm run dev
