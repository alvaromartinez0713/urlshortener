# High-Level Design — URL Shortener v1

Single monolith: one Go binary + PostgreSQL, with an in-memory read cache.
Architecture: Vertical Slice Architecture + tactical DDD + hexagonal ports &
adapters. This document is the entry point to the design; the load-bearing
*why* lives in the ADRs (`docs/decisions.md`) and the visual views in the
diagrams below.

| View | Artifact |
| --- | --- |
| Architecture diagram | `docs/architecture.excalidraw` (+ `architecture-preview.png`) |
| Decision records | `docs/decisions.md` (ADR-001..003) |

## 1. Purpose and scope

Learning project (first rung of the ladder: urlshortener → rate limiter →
chat → feed → AI-native). The goal is the design practice, not the product.
v1 scope is deliberately minimal: **shorten, redirect, URL validation,
tests**. Explicitly out of v1: Redis cache, analytics, rate limiting, negative
caching (candidates for later iterations).

## 2. Containers and stack

```
Client ──HTTP──▶ [urlshortener] ──pgx──▶ [PostgreSQL]
                     │  in-memory TTL cache (read path)
```

| Container | Technology | Responsibility |
| --- | --- | --- |
| API binary | Go + Gin | Serves `POST /shorten`, `GET /:code`, `GET /healthz`; owns all business logic |
| PostgreSQL | single instance, `urls` table | Source of truth; sequence + unique index arbitrate code collisions |
| Cache | process-local TTL map | Read-path accelerator for redirects; failure-tolerant (never fails a redirect) |

The service is stateless: horizontal scale is replication of the binary.
Redis is a later iteration implementing the **same** `redirect.Cache` port.

## 3. Component architecture

The core imports nothing external (no Gin, no pgx, no SQL, no system clock —
absolute dependency rule, S5.1). Every external interaction crosses a
core-owned port; adapters are dumb translators. Boundaries are business
capabilities (slices), not technical layers.

```
cmd/api/               # minimal main: invokes app.Run
internal/
├── shorturl/            # DOMAIN (shared kernel)
│   ├── shorturl.go      #   ShortURL entity: validate + code assignment in constructor;
│   │                    #   trusted rehydration constructor (no revalidation)
│   ├── base62.go        #   alphabet + IsPossibleCode shape predicate
│   ├── codegenerator.go #   CodeGenerator port (sequence-driven)
│   └── errors.go        #   domain errors as values
├── shorten/             # SLICE: write path
│   ├── usecase.go       #   Shorten(ctx, longURL) (shorturl.ShortURL, error)
│   ├── ports.go         #   Repository (save), Sequences (next value)
│   ├── handler.go       #   Gin adapter; composes short_url from BaseURL
│   └── problems.go      #   slice error → RFC 9457 problem mapping
├── redirect/            # SLICE: read path (cache-first)
│   ├── usecase.go       #   Get→miss→Finder→Put orchestration; silent degrade
│   ├── ports.go         #   Finder (returns ShortURL entity), Cache (Get/Put)
│   ├── handler.go       #   Gin adapter (301 / 404)
│   └── problems.go
├── api/                 # HTTP delivery: router + middleware chain
│   └── middleware/      #   requestid.go, request_logger.go, problem_renderer.go
├── app/                 # Bootstrap: Run orchestrates specific setup functions
└── platform/            # Adapters + infrastructure (importable by wiring only)
    ├── config/          #   THE single env reader; fail-early validation
    ├── postgres/        #   Connect (pooled, timeouts), goose migrations, repository adapter
    ├── cache/memory.go  #   TTL map, max-entries cap, lazy expiry
    ├── httpx/           #   RFC 9457 problem builder + ProblemError
    ├── logx/            #   context-aware slog handler (request_id injection)
    └── requestid/       #   id generation, sanitization, ctx key
internal/testsupport/   # test-only: shared testcontainers Postgres
```

Use cases are transport-agnostic (written as if serving a CLI or gRPC) and
return the domain concept they produced — the `ShortURL` entity, never a
presentation-shaped DTO. The core never logs: it speaks in outcomes;
adapters own failure observability.

## 4. Data model

Single table (S6):

```sql
urls(id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY, -- modern spelling of bigserial semantics
     code text UNIQUE NOT NULL, long_url text NOT NULL,
     created_at timestamptz NOT NULL default now())
```

- Codes are **Base62 encodings of the database sequence value**; the unique
  index is the collision arbiter, with bounded retry (3 attempts → 500).
- Codes are **immutable in v1**: the cache TTL bounds memory, not
  consistency — no invalidation exists or is needed.
- Migrations: goose over embedded SQL (`Up`/`Down`), fresh-DB semantics.

## 5. API surface

| Endpoint | Request | Response |
| --- | --- | --- |
| `POST /shorten` | `{"url": "..."}` | `201` `{"code", "short_url"}` |
| `GET /:code` | — | `301` redirect (`Location`); unknown code → `404` problem |
| `GET /healthz` | — | `200` |
| invalid input | — | `422` problem (fixed user-safe detail; raw input only in logs) |

All errors are RFC 9457 problem documents (`application/problem+json`) with
`type` URIs, `title`, `status`, `detail`, `instance`, and extension support.
The problem `instance` id is `<request path>#<request correlation id>`.

## 6. Key flows

**Shorten (write):** handler validates shape → use case `Shorten` → domain
constructor validates URL and assigns code from sequence → repository saves →
collisions retry with a fresh sequence value → handler composes `short_url`
from `BaseURL`.

**Redirect (read, cache-first):** use case `Get` on cache → on miss,
`Finder` (repository) → `Put` result back. **Resilience rule:** a cache
failure is never a request failure — Get error degrades to the DB, Put error
is ignored; the database remains the source of truth and a degraded cache
only degrades performance.

## 7. Cross-cutting design

- **Request correlation (S30/S31):** every request gets a server-generated
  id (`requestid` middleware) returned as `X-Request-ID` and injected into
  every slog record via a context-aware handler; the problem `instance`
  reuses it, so one id greps the whole request. A
  sanitized incoming `X-Request-ID` is preserved separately as
  `client_request_id` — the client never chooses the internal id (spoofing
  and log injection are closed by construction).
- **Centralized error handling (S13, ADR-003):** middleware chain
  Recovery → RequestID → RequestLogger → ProblemRenderer (outermost first;
  the access logger sits OUTSIDE the error middleware so its line records
  the FINAL status; ProblemRenderer is INNERMOST, the single error choke
  point). Handlers only
  attach errors (`c.Error()`); one middleware renders and logs everything.
  Taxonomy: 4xx = WARN with mapped user-safe detail; 5xx = ERROR with full
  cause chain (including `errors.Join` trees) + generic problem to the user;
  internals never leak into responses.
- **Logging:** `log/slog` JSON over stdout; one INFO access line per request
  (final status, latency); structured and greppable, zero extra dependencies.
- **Configuration (S14/S23):** one `Config` struct, one env reader;
  `DATABASE_URL` required, `PORT`/`CACHE_TTL`/`CACHE_MAX_ENTRIES` validated
  at config time — garbage fails before Listen, never mid-request.
  `BASE_URL` is optional and defaults to `http://localhost:<PORT>`.

## 8. Testing strategy (ADR-002)

Testing trophy applied to hexagonal: fast core tests (domain, use cases,
httpx, api — milliseconds, no Docker) + a thin sociable e2e layer against
real Postgres via testcontainers (one shared container per package, ~12s
wall). Entry only through public behavior (handler HTTP in/out, use case
calls); doubles are hand-written fakes implementing core-owned ports,
modeled through inputs; behavior-only assertions — no interaction counting,
no mock frameworks.

## 9. Deployment and scaling

One binary, env-configured (`PORT`, `DATABASE_URL`, `BASE_URL`,
`CACHE_TTL`, `CACHE_MAX_ENTRIES`); docker-compose for local Postgres.
Stateless monolith: scale out is horizontal replication in front of one
Postgres. Scaling triggers, not anticipation: Redis (same `Cache` port),
analytics, or service splits happen only when a justified trigger appears —
the ports make the swaps surgical.

## 10. Roadmap

| Iteration | Content | Design hook already in place |
| --- | --- | --- |
| it.4 | Redis cache adapter | implements the existing `redirect.Cache` port; inherits failure-logging obligation |
| later | Negative caching (404s) | explicit out of it.3 scope |
| later | Analytics | new slice; existing slices untouched |
| ladder | rate limiter → chat → feed → AI-native | carried principles: ports, slices, behavior tests |

## 11. Decision index

- **ADR-001** — stack (Go+Gin+Postgres), monolith-first, VSA + DDD +
  hexagonal, principles over recipes, RFC 9457 errors.
- **ADR-002** — testing pillars: entry-point testing, port-only doubles,
  behavior-only assertions, fast feedback.
- **ADR-003** — centralized error handling (ProblemRenderer) + two-audience
  contract + slog JSON logging.
