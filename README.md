# ACIS — Distributed Household Financial Ledger

[![Go Version](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go)](https://go.dev/)
[![Stdlib HTTP](https://img.shields.io/badge/HTTP-net%2Fhttp_ServeMux-00ADD8)](https://pkg.go.dev/net/http)
[![gRPC](https://img.shields.io/badge/RPC-gRPC_%2B_Protobuf-244c5a)](https://grpc.io/)
[![Apache Kafka](https://img.shields.io/badge/Streaming-Apache_Kafka_KRaft-231F20?logo=apachekafka)](https://kafka.apache.org/)
[![Redis](https://img.shields.io/badge/Cache-Redis_7_Fail--Open-DC382D?logo=redis)](https://redis.io/)
[![Grafana](https://img.shields.io/badge/Observability-Prometheus_%2B_Grafana-F46800?logo=grafana)](https://grafana.com/)

**ACIS** is a multi-tenant household financial ledger and approval workflow platform engineered in **100% pure Golang stdlib (`net/http.ServeMux`)**, **gRPC**, **Apache Kafka (KRaft)**, **Redis**, and **PostgreSQL Row-Level Security (RLS)**, accompanied by a Vue 3 SPA and a turnkey **Prometheus + Grafana** observability stack.

---

## System Architecture

ACIS separates transactional ledger writes from notification reads/processing using a **CQRS-Lite** architecture compiled from a single idiomatic Go module (`backend/`):

```
┌───────────────────────────┐        ┌───────────────────────────────────────────┐
│ Vue 3 SPA (:5173)         │        │ acis_api (cmd/api :8080)                  │
│ • 1-Click Demo Login      │───────▶│ • Pure Go 1.22+ net/http.ServeMux         │
│ • Wallets & Proposals     │  REST  │ • ES256 JWKS Auth + Ephemeral Local Dev   │
│ • Notifications Feed      │  JWT   │ • Exact int64 Cent Math & Lock Ordering   │
└───────────────────────────┘        │ • Fail-Open Redis Cache-Aside             │
                                     └──────┬──────────────┬─────────────┬───────┘
┌───────────────────────────┐               │              │             │
│ cmd/loadtest              │───────────────┘              │             │ Sync gRPC (:9090)
│ Concurrent Go Benchmark   │   Dual-Pool RLS              │ Outbox      │ (Fail-Open GET)
└───────────────────────────┘   (userDB / adminDB)         │ Relay       ▼
                                            ▼              │      ┌───────────────────────────────┐
                                  ┌──────────────────┐     │      │ acis_worker (cmd/worker)      │
                                  │ PostgreSQL 15    │     │      │ • Kafka Consumer Group        │
                                  │ • RLS Policies   │     ▼      │ • Redis SETNX Event Dedup     │
                                  │ • Outbox Table   │  ┌───────┐ │ • Atomic Redis Unread Counter │
                                  │ • Notifications  │─▶│ Kafka │─┤ • Poison-Pill DLQ Routing     │
                                  └──────────────────┘  │ KRaft │ │ • gRPC Server (:9090)         │
                                                        └───────┘ └──────┬────────────────────────┘
                                                                         │ /metrics (:8080 & :9091)
                                                                         ▼
                                                           ┌─────────────────────────────┐
                                                           │ Prometheus + Grafana (:3000)│
                                                           └─────────────────────────────┘
```

---

## Key Engineering Highlights

- **Pure Go Native HTTP (`net/http.ServeMux`, Zero Framework)**: Built directly on Go 1.22+ method/path routing (`PATCH /api/v1/family/wallets/{id}`) and composable `func(http.Handler) http.Handler` middlewares (recovery, OWASP security headers, CORS, `X-Transaction-ID` tracing, Prometheus RED metrics keyed by `r.Pattern`, request size limits, timeouts, and token-bucket rate limiting).
- **PostgreSQL Multi-Tenant Row-Level Security (RLS) with Dual Pools**: `acis_api` injects parameterized JWT claims (`set_config('request.jwt.claims', ...)`) and executes `SET LOCAL ROLE authenticated` inside every `userDB` transaction (`NOBYPASSRLS`), isolating tenant data at the database engine level while reserving `adminDB` strictly for background workers and migrations.
- **Financial Precision, Deadlock Prevention & Sargable SQL**:
  - Ledger arithmetic runs in integer cents (`internal/shared/money`) to eliminate IEEE-754 floating-point drift.
  - Inter-wallet transfers (`allocation`) acquire `SELECT ... FOR UPDATE` row locks in deterministic lexical ID order (`firstID < secondID`) to prevent PostgreSQL deadlocks.
  - Monthly transaction queries use sargable half-open timestamp ranges (`created_at >= start AND created_at < end`) backed by composite index `(family_id, created_at DESC)`.
- **Transactional Outbox -> Apache Kafka (KRaft) + DLQ**:
  - Four business events (`wallet.low_balance` on threshold crossing, `proposal.created`, `proposal.approved`, `proposal.rejected`) are atomically written to `pending_notifications` within the same ACID transaction as ledger updates.
  - The Outbox relay publishes to `acis.events.v1` using `family_id` as the Kafka partition key to preserve per-family event ordering and prunes `'sent'` rows older than 7 days.
  - `acis_worker` guarantees idempotent ingestion via Redis `SETNX` (`notif:dedup:{event_id}`) + `ON CONFLICT (event_id) DO NOTHING`, retries transient errors with backoff, and routes poison pills to `acis.events.dlq.v1`.
- **Service-to-Service gRPC + Fail-Open Resilience**:
  - `acis_api` queries `acis_worker` over Protobuf/gRPC (`NotificationService`) authenticated with constant-time `x-internal-secret` metadata verification and `x-transaction-id` trace propagation.
  - Both Redis Cache-Aside (`member_ctx` & `family_wallets`) and gRPC notification reads fail open so auxiliary outages never block core financial transactions.
- **1-Command Turnkey Observability & Demo**: When `SUPABASE_JWKS_URL` is unset in non-release mode, `acis_api` boots with an in-memory **Ephemeral ES256 JWKS** signer and exposes `POST /api/v1/dev/demo-session` so reviewers can launch the entire stack and inspect live metrics in Grafana immediately.

---

## Repository Layout

```text
acis/
├── .github/workflows/ci.yml     # Go vet, -race tests, benchmarks, Vite build, Docker checks
├── backend/                     # Go 1.26 module (github.com/Bainandhika/acis/backend)
│   ├── cmd/
│   │   ├── api/                 # acis_api (HTTP :8080, Outbox relay, gRPC client)
│   │   ├── worker/              # acis_worker (Kafka consumer + DLQ, gRPC :9090, /metrics :9091)
│   │   ├── migrate/             # SQL migration runner
│   │   └── loadtest/            # Concurrent Go benchmark CLI
│   ├── internal/
│   │   ├── config/              # 12-factor env + YAML loader with automatic fallback
│   │   ├── domain/              # authentication, family, transaction, notificationcenter
│   │   ├── events/              # Kafka DomainEvent & DLQEnvelope schemas
│   │   ├── infrastructure/      # bootstrap, database, kafka, metrics, middleware, notification, worker
│   │   ├── pb/notificationv1/   # Protobuf schema & generated gRPC stubs
│   │   └── shared/              # cache (Redis + TokenBucket), errors, httputil, logger, money
│   └── Dockerfile               # Multi-stage build producing /app/api, /app/worker, /app/migrate
├── frontend/                    # Vue 3 + Vite + Pinia + Tailwind v4 (+ Nginx Dockerfile)
├── migrations/                  # Clean 3-file SQL baseline (schema, RLS, composite indexes)
├── deploy/
│   ├── postgres/                # Local Supabase-compatible auth.uid() & acis_app init SQL
│   └── observability/           # Prometheus config + auto-provisioned Grafana dashboard
├── Makefile
└── docker-compose.yml
```

---

## Quick Start (1-Command Turnkey Stack)

### Prerequisites
- Docker & Docker Compose
- Go 1.26+ & Node.js 20+ (optional, for running local tests/loadtest outside containers)

### Launch Full Stack
```bash
make up
# or: docker compose up -d --build
```

Once healthy, open:
- **Web App (Vue 3 SPA):** `http://localhost:5173` — click **Masuk Demo Lokal (Admin)** or **Masuk Demo Lokal (Member)** to test end-to-end proposals, wallet `minimum_limit` alerts, and Kafka -> gRPC notifications without needing external Supabase keys.
- **Grafana Live Dashboard:** `http://localhost:3000` (anonymous viewer enabled; open **ACIS -> ACIS Distributed Systems Overview**).
- **Backend Health & Metrics:** `http://localhost:8080/api/v1/health` and `http://localhost:8080/metrics`.
- **Prometheus:** `http://localhost:9093`.

---

## Testing & Performance Benchmarking

### Run Unit, Race & Integration Tests
```bash
make test
# Backend only: cd backend && go vet ./... && go test -race -v ./...
```

### Run Go Native Microbenchmarks
```bash
make bench
# Runs allocs/op & ns/op benchmarks on exact cent math, parallel token bucket, and pure stdlib middleware chain
```

### Run Live Concurrent Load Test (Drives Live Grafana Charts)
```bash
make loadtest
# Equivalent: cd backend && go run ./cmd/loadtest -url http://localhost:8080 -c 20 -d 15s
```
