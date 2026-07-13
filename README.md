# MarketFlow — Post-Trade Netting & Settlement Pipeline

[![CI](https://github.com/ABHIJEET-MUNESHWAR/MarketFlow/actions/workflows/ci.yml/badge.svg)](https://github.com/ABHIJEET-MUNESHWAR/MarketFlow/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Coverage](https://img.shields.io/badge/coverage-78%25-brightgreen.svg)](#test-results)
[![Stars](https://img.shields.io/github/stars/ABHIJEET-MUNESHWAR/MarketFlow?style=social)](https://github.com/ABHIJEET-MUNESHWAR/MarketFlow/stargazers)
[![Issues](https://img.shields.io/github/issues/ABHIJEET-MUNESHWAR/MarketFlow)](https://github.com/ABHIJEET-MUNESHWAR/MarketFlow/issues)
[![Last commit](https://img.shields.io/github/last-commit/ABHIJEET-MUNESHWAR/MarketFlow)](https://github.com/ABHIJEET-MUNESHWAR/MarketFlow/commits)

A production-grade **post-trade settlement pipeline** in Go. It ingests trades, performs
**multilateral netting** into settlement obligations, and settles a date's batch through a
settlement rail using a **generic bounded parallel worker pool** — with retry, circuit
breaker, and timeout on every rail submission, an event-sourced instruction lifecycle, and
an advisory AI **settlement-break predictor**. Served over a typed GraphQL API.

## Table of Contents

- [Highlights](#highlights)
- [Architecture](#architecture)
- [Component details](#component-details)
- [Settlement flow](#settlement-flow)
- [Instruction state machine](#instruction-state-machine)
- [Multilateral netting](#multilateral-netting)
- [Parallel batch pipeline](#parallel-batch-pipeline)
- [GraphQL API](#graphql-api)
- [Configuration](#configuration)
- [Observability](#observability)
- [Getting started](#getting-started)
- [Docker & monitoring stack](#docker--monitoring-stack)
- [Testing](#testing)
- [Test results](#test-results)
- [Benchmarks & complexity](#benchmarks--complexity)
- [Project structure](#project-structure)
- [Design guidelines self-evaluation](#design-guidelines-self-evaluation)

## Highlights

- **Multilateral netting** — `NetTrades` collapses many trades into one obligation per
  (settlement date, account, symbol) with a signed net securities quantity and a signed net
  cash leg (a pure, deterministic function).
- **Generic parallel pipeline** — `pipeline.ParallelMap[In, Out]` is a bounded worker pool
  that preserves input order, applies back-pressure, and fails undispatched items with the
  context error on cancellation (verified under `-race`).
- **Resilient settlement** — every rail submission is wrapped in retry (jittered backoff) +
  circuit breaker + timeout; a transient rail failure is retried, a rail outage fails the
  instruction cleanly.
- **Event-sourced lifecycle** — instructions move `PENDING → SUBMITTED → SETTLED | FAILED`
  (with `FAILED → SUBMITTED` retry), emitting events at each step.
- **Date-partitioned storage** — trades are partitioned by settlement date so a batch reads
  only its date's partition.
- **Advisory AI** — a heuristic break predictor (optionally LLM-refined, floor-bounded,
  fail-safe) flags instructions likely to break; it never gates settlement.
- **Fully observable** — structured `slog` logs, Prometheus metrics, health probes, Grafana
  dashboard, alert rules + Alertmanager.

## Architecture

```mermaid
flowchart TD
    client[API client] -->|GraphQL| api[GraphQL API layer]
    api --> svc[Application service - CQRS]
    subgraph core[Application core - no I/O frameworks]
        svc --> net[Multilateral netting - pure]
        svc --> pool[ParallelMap - bounded worker pool]
        svc --> instr[Instruction aggregate + events]
        svc --> res[Resilience - retry breaker timeout]
    end
    svc -->|Save by date| trades[(Trade repository)]
    svc -->|Save / Update| irepo[(Instruction repository)]
    svc -->|Submit| rail[Settlement rail]
    svc -->|Predict| ai[AI break predictor]
    svc -->|Publish events| bus[Ordered event bus]
    api --> metrics[Prometheus /metrics]
    api --> health[/healthz /readyz/]
```

## Component details

| Component | Package | Responsibility |
|---|---|---|
| Trade | `internal/domain` | Validated trade, signed securities + cash legs |
| Netting | `internal/domain` | `NetTrades` multilateral netting (pure) |
| Instruction aggregate | `internal/domain` | Settlement lifecycle state machine + events |
| Money / Quantity | `internal/domain` | Overflow-safe fixed-point types |
| ParallelMap | `internal/pipeline` | Generic bounded, ordered, cancel-aware worker pool |
| Ports | `internal/ports` | Repositories, publisher, rail, predictor, clock, ids |
| Application service | `internal/app` | CQRS ingest + batch settlement orchestration |
| AI predictor | `internal/adapters/ai` | Heuristic + LLM break predictor (advisory) |
| Repositories | `internal/adapters/memory` | Date-partitioned trades + instructions |
| Settlement rail | `internal/adapters/memory` | Simulated venue with failure knobs |
| Event bus | `internal/adapters/memory` | In-order per-subscriber pub/sub |
| Resilience | `internal/resilience` | Generic retry, breaker, rate limiter, bulkhead, timeout |
| GraphQL API | `internal/graphqlapi` | Schema, resolvers, HTTP server |
| Observability | `internal/observability` | slog logger + Prometheus metrics |

## Settlement flow

```mermaid
sequenceDiagram
    participant C as Client
    participant S as Service
    participant N as Netting
    participant P as ParallelMap
    participant R as Rail
    C->>S: mutation runSettlement(date)
    S->>S: load trades for date (partition)
    S->>N: NetTrades
    N-->>S: obligations (skip flat)
    S->>S: create + persist instructions (PENDING)
    S->>P: ParallelMap(instructions, workers)
    loop each instruction (bounded concurrency)
        P->>R: Submit (retry + breaker + timeout)
        R-->>P: ok / error
        P->>P: Settle or Fail
    end
    P-->>S: ordered results
    S-->>C: batch summary (settled, failed)
```

## Instruction state machine

```mermaid
stateDiagram-v2
    [*] --> PENDING
    PENDING --> SUBMITTED: submit to rail
    SUBMITTED --> SETTLED: rail confirms
    SUBMITTED --> FAILED: rail rejects
    FAILED --> SUBMITTED: retry
    SETTLED --> [*]
```

## Multilateral netting

For each `(settlement date, account, symbol)`, `NetTrades` sums the **signed securities
quantity** (buy `+qty`, sell `-qty`) and the **signed cash leg** (buy pays, sell receives).
Example — account A buys 10 @ 100 and sells 4 @ 110 of AAPL:

- net quantity = `+10 − 4 = 6.000`
- net cash = `−1000 + 440 = −560.0000`

Obligations that net flat on both legs are skipped (nothing to settle). All money math is
overflow-safe fixed-point integer arithmetic — no floats.

## Parallel batch pipeline

`pipeline.ParallelMap[In, Out](ctx, items, workers, fn)`:

- **Bounded concurrency** — at most `workers` goroutines run `fn` at once (back-pressure via
  an unbuffered dispatch channel).
- **Ordered results** — `results[i]` corresponds to `items[i]` regardless of completion
  order.
- **Cancellation-aware** — if `ctx` is (or becomes) cancelled, items that were never
  dispatched carry the context error instead of a silent zero value.

It is generic and reusable, and is exercised directly under the race detector.

## GraphQL API

Served at `POST /graphql` (GraphiQL on `GET /graphql`).

| Type | Field | Description |
|---|---|---|
| Query | `health` | Service status + rail circuit-breaker state |
| Query | `instruction(id)` | A single settlement instruction |
| Query | `instructions(limit)` | Recent instructions |
| Query | `obligations(settlementDate)` | Netting preview for a date |
| Query | `predictBreaks(limit)` | Advisory AI break predictions |
| Query | `stats` | Trade + instruction counts by status |
| Mutation | `ingestTrade(...)` | Accept a trade for settlement |
| Mutation | `runSettlement(settlementDate)` | Net + settle a date's batch in parallel |

Eight root operations (>5) justify GraphQL. Import
[`postman/MarketFlow.postman_collection.json`](postman/MarketFlow.postman_collection.json).

## Configuration

| Variable | Default | Description |
|---|---|---|
| `MARKETFLOW_HTTP_ADDR` | `:8082` | Listen address |
| `MARKETFLOW_LOG_LEVEL` | `info` | Log level |
| `MARKETFLOW_RAIL_TIMEOUT` | `2s` | Per-attempt rail submission timeout |
| `MARKETFLOW_SETTLEMENT_WORKERS` | `8` | Parallel settlement worker count |
| `MARKETFLOW_RETRY_ATTEMPTS` | `3` | Rail submission retry attempts |
| `MARKETFLOW_BREAKER_FAILURES` | `10` | Failures before the rail breaker opens |
| `MARKETFLOW_RATE_LIMIT_RPS` | `1000` | Sustained ingest rate |

## Observability

- **Logs** — structured JSON via `slog`.
- **Metrics** — `GET /metrics`: `marketflow_trades_ingested_total`,
  `marketflow_instructions_total{status}`, `marketflow_settled_total`,
  `marketflow_failed_total`, `marketflow_graphql_requests_total`, and the
  `marketflow_settlement_batch_seconds` histogram.
- **Health** — `GET /healthz`, `GET /readyz`.
- **Dashboards & alerts** — Grafana dashboard + Prometheus alerts + Alertmanager under
  `monitoring/`.

## Getting started

```bash
go run ./cmd/marketflow   # starts on :8082
# ingest, then settle:
curl -s -X POST localhost:8082/graphql -H 'Content-Type: application/json' \
  -d '{"query":"mutation{ingestTrade(account:\"A\",symbol:\"AAPL\",side:\"BUY\",quantity:\"10\",price:\"100.00\",settlementDate:\"2026-07-20\"){tradeId}}"}'
curl -s -X POST localhost:8082/graphql -H 'Content-Type: application/json' \
  -d '{"query":"mutation{runSettlement(settlementDate:\"2026-07-20\"){instructions settled failed}}"}'
```

`make test`, `make race`, `make cover`, `make bench`, `make lint`, `make build`, `make docker`.

## Docker & monitoring stack

```bash
docker compose up --build
docker compose --profile monitoring up   # + Prometheus, Grafana, Alertmanager
```

Multi-stage build onto distroless nonroot; the `HEALTHCHECK` runs the binary's `--health`
probe.

## Testing

```bash
go test -race -cover ./...
```

Covers netting correctness, the instruction state machine, the parallel pipeline (ordering,
per-item errors, cancellation, bounded concurrency), date-partitioned repositories, the rail
failure knobs, the full ingest→net→settle pipeline (incl. retry and rail-outage paths), and
the GraphQL surface — under the race detector.

## Test results

Real output from `go test -race -cover ./...` (59 tests, all passing):

| Package | Coverage |
|---|---|
| `internal/adapters/system` | 100.0% |
| `internal/observability` | 100.0% |
| `internal/pipeline` | 94.4% |
| `internal/adapters/memory` | 89.4% |
| `internal/resilience` | 87.9% |
| `internal/config` | 87.5% |
| `internal/adapters/ai` | 84.2% |
| `internal/app` | 78.4% |
| `internal/domain` | 77.9% |
| `internal/graphqlapi` | 73.0% |
| **total** | **77.7%** |

## Benchmarks & complexity

From `go test -bench=. -benchmem ./internal/domain/ ./internal/pipeline/`:

| Operation | Time | Complexity |
|---|---|---|
| `NetTrades` (1,000 trades) | ~160 µs/op | O(n log n) (group + sort) |
| `MulQuantity` (overflow-safe) | ~125 ns/op | O(1) |
| `ParallelMap` (batch of n) | — | O(n / workers) wall-clock, O(n) work |

Repository `Get/Save/Update` are O(1) average; `BySettlementDate` is O(k) in the partition
size; `RunSettlement` is O(trades) to net + O(instructions / workers) to settle.

## Project structure

```
MarketFlow/
├── cmd/marketflow/          # composition root
├── internal/
│   ├── domain/              # Trade, netting, Instruction aggregate, Money, events
│   ├── pipeline/            # generic ParallelMap worker pool
│   ├── ports/               # hexagonal interfaces
│   ├── app/                 # CQRS ingest + settlement service
│   ├── adapters/
│   │   ├── memory/          # date-partitioned repos, event bus, settlement rail
│   │   ├── ai/              # heuristic + LLM break predictor
│   │   └── system/          # clock, id generator
│   ├── resilience/          # retry, breaker, rate limiter, bulkhead, timeout
│   ├── observability/       # slog logger + Prometheus metrics
│   ├── graphqlapi/          # schema, resolvers, HTTP server
│   └── config/              # env configuration
├── monitoring/ · postman/ · Dockerfile · docker-compose.yml · Makefile · .github/workflows/ci.yml
```

## Design guidelines self-evaluation

See [EVALUATION.md](EVALUATION.md) for a point-by-point mapping against the 30 engineering
guidelines.
