# MarketFlow — Engineering Guidelines Self-Evaluation

Legend: ✅ fully addressed · 🟡 partial / scoped · ⬜ intentionally out of scope.

| # | Guideline | Status | How it is addressed in MarketFlow |
|---|---|---|---|
| 1 | SOLID principles | ✅ | Hexagonal core; ports = interfaces (DIP); pure netting + single-responsibility packages. |
| 2 | Microservices pattern (event-driven / CQRS / Saga) | ✅ | CQRS commands/queries + event-driven instruction lifecycle; retry/fail forms a compensating settlement saga. |
| 3 | Design patterns | ✅ | Strategy (rail/predictor), Factory (`NewInstruction`), Observer (event bus), Adapter (ports), Memento (snapshots), Template-method (settle pipeline). |
| 4 | Partitioning & sharding | ✅ | Trade repository **partitioned by settlement date**. |
| 5 | Timeouts, retry, fault tolerance | ✅ | Retry (jittered backoff) + timeout on every rail submission; transient failures retried, outages fail cleanly. |
| 6 | Rate limiting & circuit breaker | ✅ | Token-bucket rate limiter on ingest; circuit breaker around the settlement rail. |
| 7 | Robust error handling & recovery | ✅ | Typed sentinels, `errors.Is`, optimistic concurrency, `ParallelMap` cancellation semantics, panic-recovery middleware. |
| 8 | GraphQL over REST (>5 endpoints) | ✅ | 8 root operations; REST only for `/healthz`, `/readyz`, `/metrics`. |
| 9 | Unit + integration test coverage | ✅ | 59 tests, 78% total, race-clean; see README. |
| 10 | Project structure | ✅ | `cmd/` + layered `internal/` incl. a dedicated `pipeline/` package. |
| 11 | Modular, reusable components | ✅ | Generic `ParallelMap` + shared resilience/observability/system packages. |
| 12 | Idiomatic 3rd-party libraries | ✅ | `graphql-go`, `prometheus/client_golang`, `google/uuid`; Go idioms replace Rust crates. |
| 13 | Generative + Agentic AI | ✅ | LLM break predictor, floor-bounded + fail-safe, advisory-only (never gates settlement). |
| 14 | Idiomatic patterns & best practices | ✅ | Small interfaces, value objects, table-driven tests, context propagation, generics. |
| 15 | Generics | ✅ | `pipeline.ParallelMap[In, Out]`, `Summarize[Out]`, generic resilience primitives. |
| 16 | Anchor framework | ⬜ | N/A — off-chain settlement service. |
| 17 | README + setup + diagrams + TOC + badges | ✅ | README with TOC, badges, mermaid architecture/sequence/state diagrams. |
| 18 | Performance, reliability, maintainability | ✅ | Fixed-point money, bounded parallelism, benchmarks, clean layering. |
| 19 | Async processing & high-performance parallelism | ✅ | **Bounded parallel settlement** via `ParallelMap`; async ordered event bus. |
| 20 | Concurrency, parallelism, batch | ✅ | Batch settlement with a bounded worker pool; concurrency verified under `-race`. |
| 21 | Systematic logging & observability | ✅ | `slog` JSON + Prometheus metrics on every command and GraphQL op. |
| 22 | Happy path + edge cases | ✅ | Netting/flat/retry/rail-outage/idempotency/validation/cancellation/version-conflict tested. |
| 23 | Clean, composable, extensible | ✅ | New rails/predictors/stores drop in without touching the core. |
| 24 | Well-thought interfaces, config, structure | ✅ | Minimal ports, twelve-factor config, layered packages. |
| 25 | Type system enforces constraints | ✅ | Newtypes (`Money`, `Quantity`, `Side`, `InstructionStatus`), adjacency-map state machine, unexported aggregate fields, generic result types. |
| 26 | Benchmarks & complexity | ✅ | `bench_test.go` for netting + money; complexity table in README. |
| 27 | Monitoring (Prometheus/Grafana/Alertmanager) | ✅ | Prometheus scrape + alerts, Alertmanager route, provisioned Grafana dashboard. |
| 28 | CI/CD pipeline | ✅ | GitHub Actions: gofmt, vet, race tests + coverage, golangci-lint. |
| 29 | Dockerfile | ✅ | Multi-stage distroless nonroot with a `--health` HEALTHCHECK. |
| 30 | Postman collection | ✅ | `postman/MarketFlow.postman_collection.json` (ingest → obligations → runSettlement). |

**Notes / candid gaps.** Repositories are in-memory but production-shaped (date-partitioned,
idempotent, optimistic-concurrency); a Postgres adapter partitioned by settlement date
implements the same ports. The settlement rail is simulated with failure knobs; a real
DvP/CSD connector is the natural next adapter. `cmd/main` is exercised by the live smoke test
rather than unit tests.
