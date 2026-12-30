# High-Throughput Concurrent Transaction Log Aggregator

Concurrent log ingestion and real-time operational telemetry service built in **Go** using a bounded goroutine worker pool, channel pipelines, PostgreSQL persistence, and a thread-safe REST metrics API. Serves as the upstream event producer for [`Fraud-Detection-Pipeline`](https://github.com/sreenithadamayapally83/Fraud-Detection-Pipeline).

## End-to-End Pipeline Context

```mermaid
flowchart LR
    A[Go Generator<br/>100k Events] --> B[Concurrent Worker Pool<br/>10 Goroutines + Channels]
    B --> C[(PostgreSQL<br/>ingestion_metrics)]
    B --> D[REST Telemetry API<br/>GET /metrics :8080]
    B --> E[Downstream ETL<br/>Fraud-Detection-Pipeline]
```

## Key Engineering Highlights

* **Bounded Goroutine Worker Pool:** Decouples disk I/O (`bufio.Scanner`) from parallel log parsing across `10` worker goroutines and `sync.WaitGroup` collectors, ingesting **100,000 structured transaction logs in ~57–61 ms** (~1.6M+ events/sec).
* **Tail-Latency & Failure Telemetry:** Computes exact `p50`, `p95`, and `p99` processing latencies alongside `FAILURE` / `REJECTED` event counts, persisted to PostgreSQL (`ingestion_metrics`) and exposed live via `/metrics` (`sync.Mutex`-protected).
* **Race-Verified Concurrency:** Validated via `go test -race ./...` in GitHub Actions CI.
> **Scope Note — Ingestion & Storage:** Reads a single log file generated from synthetic test data, persists only the aggregated run summary (not raw log lines) to PostgreSQL (`ingestion_metrics`), and exposes a read-only `GET /metrics` endpoint.
## Quickstart

## Quickstart

```bash
# 1. Generate 100,000 structured transaction logs
go run generator/generator.go

# 2. Run concurrent aggregator, persist metrics to Postgres, and start :8080 API
go run processor/processor.go

# 3. Query live operational telemetry
curl http://localhost:8080/metrics

# 4. Run unit & race-detector tests
go test -race -v ./...
```