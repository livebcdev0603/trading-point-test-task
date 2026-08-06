# Company Service

REST microservice for managing companies. Supports create, patch, delete and get operations with JWT authentication on mutating endpoints and Kafka event publishing.

## Stack

- Go
- PostgreSQL
- Kafka
- JWT (HS256)
- Docker / Docker Compose
- golangci-lint

## Quick start (Docker)

```bash
docker compose up -d --build
```

API: `http://localhost:8080`

Default credentials:

- username: `admin`
- password: `admin123`

## Local development

### Prerequisites

- Go 1.22+ (Go 1.26 used in Docker image)
- Docker and Docker Compose
- (optional) [golangci-lint](https://golangci-lint.run/)

### 1. Start dependencies

```bash
make deps-up
```

This starts PostgreSQL and Kafka.

### 2. Run the service

```bash
go mod tidy
make run
```

Configuration defaults live in `configs/config.yaml`. Environment variables override selected fields (see `.env.example`).

### 3. Obtain a token

```bash
curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}'
```

### 4. API examples

Create:

```bash
TOKEN=<access_token>

curl -s -X POST http://localhost:8080/api/v1/companies \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "Acme",
    "description": "Sample company",
    "amount_of_employees": 120,
    "registered": true,
    "type": "Corporations"
  }'
```

Get (public):

```bash
curl -s http://localhost:8080/api/v1/companies/<company-id>
```

Patch:

```bash
curl -s -X PATCH http://localhost:8080/api/v1/companies/<company-id> \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"amount_of_employees": 150}'
```

Delete:

```bash
curl -s -X DELETE http://localhost:8080/api/v1/companies/<company-id> \
  -H "Authorization: Bearer $TOKEN"
```

## Company model

| Field | Type | Rules |
|---|---|---|
| id | UUID | generated |
| name | string | required, unique, max 15 |
| description | string | optional, max 3000 |
| amount_of_employees | int | required, >= 0 |
| registered | bool | required |
| type | enum | `Corporations`, `NonProfit`, `Cooperative`, `Sole Proprietorship` |

## Auth

- `POST /api/v1/auth/login` issues a JWT
- Create / Patch / Delete require `Authorization: Bearer <token>`
- Get is public

Users are configured in `configs/config.yaml` under `auth.users`.

## Events

When Kafka is enabled, mutating operations publish to topic `company.events`:

- `company.created`
- `company.updated`
- `company.deleted`

Disable Kafka with `KAFKA_ENABLED=false` (or `kafka.enabled: false` in config). The service then uses a no-op producer.

## Configuration

Primary file: `configs/config.yaml`

Useful overrides:

| Variable | Description |
|---|---|
| `DB_HOST` / `DB_PORT` / `DB_USER` / `DB_PASSWORD` / `DB_NAME` | PostgreSQL |
| `KAFKA_BROKERS` | comma-separated brokers |
| `KAFKA_TOPIC` | event topic |
| `KAFKA_ENABLED` | `true` / `false` |
| `JWT_SECRET` | JWT signing secret |
| `LOG_LEVEL` | `debug` / `info` / `warn` / `error` |
| `SERVER_PORT` | HTTP port |

## Tests

Unit tests:

```bash
make test
```

Integration tests (requires Postgres via `make deps-up`):

```bash
make test-integration
```

## Linting

```bash
golangci-lint run ./...
# or
make lint
```

## Health endpoints

- `GET /healthz` — liveness
- `GET /readyz` — readiness (database ping)

## Project layout

```
cmd/server          application entrypoint
configs             configuration
internal/auth       JWT login/validation
internal/config     config loading
internal/domain     models and errors
internal/events     Kafka producer
internal/handler    HTTP handlers
internal/middleware HTTP middleware
internal/migrate    DB migrations runner
internal/repository PostgreSQL access
internal/service    business logic
migrations          SQL migrations
test/integration    integration tests
```

## Production notes

- Change `JWT_SECRET` and default passwords before deployment
- Prefer managed PostgreSQL and Kafka
- The Docker image is a multi-stage build with a non-root runtime user
- Migrations run automatically on service startup
