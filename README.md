# ejina-microgrid

Black-start management service for the Ejina distributed-generation microgrid. It coordinates
the battery energy storage station, wind/PV sources and served loads through a main-grid fault
and restoration sequence, including automatic synchronisation back to the grid, battery
telemetry ticks, inspections and maintenance work orders.

The service is written in **Go 1.26**, exposes a JSON HTTP API on port **56574**, and keeps all
state in an in-memory store (suitable for a single-instance control node).

## Requirements

- Go 1.26 (see `go.mod`)
- Docker (optional, for containerised builds)

## Build

```sh
go build ./...
go build -o ejina-server ./cmd/ejina-server
```

## Run

```sh
./ejina-server                 # listens on :56574
./ejina-server -config conf.json
```

Configuration is loaded from an optional JSON file and then overridden by environment
variables. Defaults (see `internal/config/config.go`):

| Setting                 | Default   | Env var              |
| ----------------------- | --------- | -------------------- |
| HTTP address            | `:56574`  | `HTTP_ADDR`          |
| Initiation SLA          | `10m`     | `INITIATE_SLA`       |
| Report SLA              | `30m`     | -                    |
| SOC shed threshold      | `30`      | `SOC_SHED_THRESHOLD` |
| Temperature limit       | `45`      | `TEMP_LIMIT_C`       |
| SOC drain per tick      | `0.5`     | -                    |
| Storage rated power     | `5000`    | -                    |

## Docker

```sh
docker build -t ejina-microgrid .
docker run --rm -p 56574:56574 ejina-microgrid
```

The `Dockerfile` is a multi-stage build on `golang:1.26` producing a distroless non-root image
that exposes port **56574**.

## HTTP API

All endpoints are JSON. Successful state transitions return `{"ok":true}`; errors return
`{"error":"..."}` with an appropriate status code (`400` bad request, `404` not found,
`409` conflicting state-machine transition).

### Health
- `GET /healthz`

### Plans
- `GET /plans`
- `POST /plans` — `{id, soc, temp_c, loads[]}`
- `GET /plans/{id}`
- `POST /plans/{id}/initiate` — `{fault_at}`
- `POST /plans/{id}/form-storage`
- `POST /plans/{id}/form-island`
- `POST /plans/{id}/loads/{loadID}/restore`
- `POST /plans/{id}/loads/{loadID}/shed`
- `POST /plans/{id}/pause`
- `POST /plans/{id}/resume`
- `POST /plans/{id}/begin-reconnect`
- `POST /plans/{id}/complete-reconnect` — `{sync_params:{frequency_hz,island_freq_hz,voltage_kv,island_voltage_kv,phase_diff_deg}}`
- `POST /plans/{id}/fail-reconnect`
- `POST /plans/{id}/fail`

### Telemetry
- `POST /plans/{id}/tick-soc` — drains SOC by the configured amount and auto-sheds tertiary loads below the threshold
- `POST /plans/{id}/tick-alarm` — `{temp_c}`, raises/pauses on over-temperature

### Inspections & work orders
- `POST /plans/{id}/inspect` — `{infrared_temp_c, cell_voltage_v, idempotency_key}`
- `GET /plans/{id}/work-orders`
- `GET /plans/{id}/inspections`
- `POST /work-orders/{id}/report`
- `POST /work-orders/{id}/schedule-repair`
- `POST /work-orders/{id}/resolve`
- `POST /work-orders/{id}/cancel`

## Project layout

```
cmd/ejina-server/        main entry point
internal/config/         configuration loading
internal/domain/         black-start, storage, work-order and sync domain model
internal/store/          concurrency-safe in-memory store
internal/app/            application service orchestrating use cases
internal/httpapi/        JSON HTTP handlers
```

## Test

```sh
go test -timeout=120s -count=1 ./...
```
