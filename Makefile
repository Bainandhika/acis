.PHONY: up down reset test bench loadtest logs

up:
	docker compose up -d --build

down:
	docker compose down

reset:
	docker compose down -v
	docker compose up -d --build

test:
	cd backend && go vet ./... && go test -race -v ./...
	cd frontend && node --test src/lib/supabase.test.js && npm run build

bench:
	cd backend && go test -bench=. -benchmem -run=^$$ ./internal/shared/money ./internal/shared/cache ./internal/infrastructure/middleware

loadtest:
	cd backend && go run ./cmd/loadtest -url http://localhost:8080 -c 20 -d 15s

logs:
	docker compose logs -f acis_api acis_worker
