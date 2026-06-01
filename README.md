# vaultgate

Lightweight API gateway in Go. Reverse-proxies requests to downstream services with path-based routing, JWT authentication, per-client rate limiting, and structured logging.

Built on Go's `net/http` stdlib and `httputil.ReverseProxy`. Three external dependencies: `gopkg.in/yaml.v3` for route config, `golang-jwt/jwt/v5` for token validation, `golang.org/x/time/rate` for token bucket rate limiting.

## Features

- **Reverse proxy** with path-prefix routing to multiple downstream services
- **JWT authentication** (HMAC-SHA256) with configurable skip paths
- **Per-client rate limiting** using token bucket algorithm (burst + sustained rate)
- **Middleware chain**: recovery, request ID, logging, rate limit, auth
- **YAML route config** for multi-service deployments
- **Structured JSON logging** via `log/slog` with request IDs for distributed tracing
- **Graceful shutdown** that drains in-flight requests on SIGTERM/SIGINT
- **Multi-stage Docker build** into scratch (~8MB final image)

## Quick start

```bash
# Run with defaults (proxies everything to localhost:9090)
go run .

# Health check
curl http://localhost:8080/health
```

## Configuration

All settings via environment variables. Every field has a default so the server starts with zero config.

| Variable | Default | Description |
|---|---|---|
| `VAULTGATE_PORT` | `8080` | Server listen port |
| `VAULTGATE_READ_TIMEOUT` | `10s` | Max time to read request |
| `VAULTGATE_WRITE_TIMEOUT` | `15s` | Max time to write response |
| `VAULTGATE_IDLE_TIMEOUT` | `60s` | Keep-alive idle timeout |
| `VAULTGATE_SHUTDOWN_TIMEOUT` | `10s` | Grace period for in-flight requests |
| `VAULTGATE_DOWNSTREAM_URL` | `http://localhost:9090` | Single downstream target (used when no routes file) |
| `VAULTGATE_ROUTES_FILE` | *(none)* | Path to YAML routes file |
| `VAULTGATE_JWT_SECRET` | *(none)* | HMAC-SHA256 signing key (auth disabled if unset) |
| `VAULTGATE_RATE_LIMIT_RPS` | `10` | Sustained requests/sec per client |
| `VAULTGATE_RATE_LIMIT_BURST` | `20` | Max burst per client |

## Multi-service routing

Create a `routes.yaml`:

```yaml
routes:
  - prefix: "/api/users"
    target: "http://users-service:8001"
  - prefix: "/api/orders"
    target: "http://orders-service:8002"
  - prefix: "/"
    target: "http://default-service:8000"
```

```bash
VAULTGATE_ROUTES_FILE=routes.yaml go run .
```

Routes use longest-prefix matching. `/api/users/123` matches `/api/users` over `/`.

## JWT authentication

Set `VAULTGATE_JWT_SECRET` to enable. Requests must include `Authorization: Bearer <token>`. Health check (`/health`) bypasses auth.

```bash
VAULTGATE_JWT_SECRET=my-secret go run .

# Rejected (no token)
curl http://localhost:8080/api/test
# {"error":"unauthorized","message":"missing authorization header"}

# Accepted
curl -H "Authorization: Bearer <valid-token>" http://localhost:8080/api/test
```

Generate test tokens:

```bash
go run testdata/gentoken.go my-secret test-user
```

## Request flow

```
Client -> Recovery -> RequestID -> Logging -> RateLimit -> Auth -> ServeMux -> ReverseProxy -> Downstream
```

Each middleware can short-circuit the chain. Rate-limited requests get `429` before touching auth. Unauthenticated requests get `401` before reaching the proxy. Every request is logged with method, path, status, duration, and request ID regardless of outcome.

## Docker

```bash
# Build (~8MB image)
docker build -t vaultgate .

# Run with docker-compose (gateway + sample downstream)
docker compose up
```

## Tests

```bash
go test -v -race ./...
```

27 tests covering config loading, middleware behavior, JWT validation, rate limit token bucket mechanics, and middleware chain ordering.

## Project structure

```
vaultgate/
├── main.go                         Entry point, wiring, graceful shutdown
├── routes.yaml                     Sample multi-service route config
├── Dockerfile                      Multi-stage build into scratch
├── docker-compose.yaml             Gateway + sample downstream
├── internal/
│   ├── config/
│   │   ├── config.go               Env vars + YAML routes + validation
│   │   └── config_test.go
│   ├── middleware/
│   │   ├── chain.go                Middleware composition
│   │   ├── requestid.go            X-Request-ID generation/passthrough
│   │   ├── logging.go              Structured request/response logging
│   │   ├── recovery.go             Panic recovery
│   │   ├── auth.go                 JWT (HS256) authentication
│   │   ├── ratelimit.go            Per-client rate limit enforcement
│   │   └── middleware_test.go
│   ├── proxy/
│   │   └── proxy.go                Multi-target reverse proxy router
│   └── ratelimit/
│       ├── limiter.go              Limiter interface
│       ├── memory.go               In-memory token bucket with cleanup
│       └── memory_test.go
└── testdata/
    ├── downstream.go               Configurable echo server for testing
    └── gentoken.go                 JWT token generator for testing
```
