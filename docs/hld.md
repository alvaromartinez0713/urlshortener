# High-Level Design — URL Shortener v1

Single monolith: one Go binary + PostgreSQL, with an in-memory read cache.
Architecture: Vertical Slice Architecture with Clean layering inside each
slice + tactical DDD; the vocabulary history (hexagonal → Clean) is recorded
in ADR-004. This document is the entry point to the design; the load-bearing
*why* lives in the ADRs (`docs/decisions.md`) and the visual views in the
diagrams below.

| View | Artifact |
| --- | --- |
| Architecture diagram | `docs/architecture.excalidraw` (authoritative source; `architecture-preview.png` is a static export that may lag label edits) |
| Decision records | `docs/decisions.md` (ADR-001..005) |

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

Vertical Slice Architecture with Clean layering INSIDE each slice; no
hexagonal vocabulary. The dependency rule is compile-enforced: a slice
root importing its own api/ or data/ (or another slice) does not build.

**Ring map** — Clean Architecture circles are import directions, not
carpetas; this table is the authoritative package→ring mapping:

| Ring | Packages (rule: depends only on inner rings) |
|------|------|
| Frameworks/Drivers (outermost) | `cmd/api/main.go` (composition root), `internal/config` (env knobs only), `internal/drivers/*`, every framework: gin, pgx, goose |
| Interface Adapters | `internal/api` (router, middleware, presenter), `internal/shorten/api`, `internal/shorten/data`, `internal/redirect/api`, `internal/redirect/data` |
| Use Cases | `internal/shorten`, `internal/redirect` slice roots — they own BOTH port kinds: output (`Repository`, `CodeGenerator`, `Finder`, `Cache`) and input (`Creator`, `Resolver`) interfaces; handlers/repositories implement them without being asked |
| Entities (innermost) | `internal/shorten/valueobjects`, `internal/redirect/valueobjects`, `internal/errors` (transport-neutral taxonomy), `internal/api/requestctx` (request-scoped stdlib-only store read by the log wrapper) |

The crossing-ring inversion is compile-visible: `handlers` and `data` pass
concrete types at construction, while use cases accept only the port
interfaces. `internal/config` stays knobs-only (single env reader, no
behavior); the request-id log wrapper lives beside the context keys it
reads (`api/requestctx`). No package in an inner ring imports gin, pgx,
slog, or config.

```
cmd/api/main.go            # composition root: config → drivers → data
├── internal/
│   ├── config/            # deployment contract (single env reader), knobs only
│   ├── drivers/           # technology clients ONLY: postgres (pool+migrations), cache (memory)
│   ├── errors/            # transport-neutral taxonomy by intention (KindOf)
│   ├── api/               # HTTP presentation: router (ALL routes), middleware chain,
│   │   └── presenter/     #   RFC 9457 problem builder + ProblemFor (single error→HTTP map)
│   ├── shorten/           # SLICE create
│   │   ├── shorturl.go    #   entity: composes VOs; NewShortURL validates→code
│   │   ├── create_shorturl_uc.go  # orchestration + Repository/CodeGenerator interfaces
│   │   ├── valueobjects/  #   longurl.go (URL rules), code.go (Base62 alphabet)
│   │   ├── api/           #   handler.go (controller) + dto/
│   │   └── data/          #   repository_postgres.go (implements the uc interfaces)
│   ├── redirect/          # SLICE resolve
│   │   ├── redirect.go    #   entity + NotFound sentinel
│   │   ├── get_redirect_uc.go     # cache-first orchestration + Finder/Cache interfaces
│   │   ├── valueobjects/code.go   # alphabet shape predicate
│   │   ├── api/           #   handler.go (301 / 404)
│   │   └── data/          #   repository_postgres.go
│   └── tests/             # ALL tests by pillar: acceptance/ (fakes) + e2e/ (testcontainer)
├── docker-compose.yml     # local Postgres (dev)
├── Makefile               # build · test (pillars fast→slow) · run · compose
└── env.example            # variable names only, never values
```

Value objects own every attribute rule (validated by constructor;
immutable); the entity only enforces composition invariants and obeys
trusted rehydration from storage; the use case is pure orchestration and
consumes interfaces declared beside it, implemented by data/ (which uses
drivers/ clients). Cross-slice coupling is forbidden — redirect no longer
imports shorten's model; the shared alphabet rule is pinned by the
acceptance crosscheck test (`internal/tests/acceptance/crosscheck_test.go`
derives both shape predicates black-box and sweeps the encoder through
them). The core never logs: it speaks in outcomes;
technology adapters own failure observability.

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
- Migrations: goose over embedded SQL (`Up`/`Down`), fresh-DB semantics. Every
  connection carries a server-side `statement_timeout` of 10s — far above any
  legitimate single-row query — and migrations own no compatibility path for
  the older hand-rolled schema table: fresh database only.

## 5. API surface

| Endpoint | Request | Response |
| --- | --- | --- |
| `POST /shorten` | `{"url": "..."}` | `201` `{"code", "short_url"}` |
| `GET /:code` | — | `301` redirect (`Location`); unknown code → `404` problem |
| `GET /healthz` | — | `200` |
| invalid input | — | `422` problem (fixed user-safe detail; raw input only in logs) |

All errors are RFC 9457 problem documents (`application/problem+json`) with
`type` URIs, `title`, `status`, `detail`, `instance`, and extension support.
The problem `instance` id is `<request path>#<request correlation id>`. The
error→HTTP mapping is central (`internal/api/presenter`, ADR-004): errors
are classified by transport-neutral intention (internal/errors) and mapped
once — a CLI would map the same kinds differently, without touching the
slices.
## 6. Key flows

**Shorten (write):** handler validates shape → use case `Shorten` → domain
constructor validates URL and assigns code from sequence → repository saves →
collisions retry with a fresh sequence value → handler composes `short_url`
from `BaseURL`.

**Redirect (read, cache-first):** use case `Get` on cache → on miss,
`Finder` (repository) → `Put` result back. **Resilience rule:** a cache
failure is never a request failure — Get error degrades to the DB, Put error
is ignored; the database remains the source of truth and a degraded cache
only degrades performance. The engine itself stays deliberately modest — a
plain map + Mutex (lazy expiry, sizes clamped at construction, positive
results only) — because a best-effort accelerator must never break redirect
construction. Eviction detail matches the engine: eviction runs only when
a fresh key lands at the cap — one whole-map sweep of expired entries,
then one random live entry evicted; a hot eviction costs one extra Finder
hit.

## 7. Cross-cutting design

- **Request correlation (S30/S31):** every request gets a server-generated
  id (`requestid` middleware) returned as `X-Request-ID` and injected into
  every slog record via a context-aware handler; the problem `instance`
  reuses it, so one id greps the whole request. A
  sanitized incoming `X-Request-ID` is preserved separately as
  `client_request_id` — the client never chooses the internal id (spoofing
  and log injection are closed by construction).
- **HTTP server budgets:** header/read/write/idle socket timeouts bound
  slow-client connection hangs at the socket layer, not inside handlers;
  SIGINT/SIGTERM trigger a graceful shutdown that drains in-flight requests
  within a 10s deadline. These are deployment wiring (composition root),
  promoted to config knobs only when a real deployment needs to vary them.
- **Problem instance fallback:** the instance id is
  `<request path>#<request id>`; when no server request id is in context
  (diagnostics outside the request chain) a random 4-byte occurrence id
  fills the slot, so every problem document stays individually grep-able.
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
  `DATABASE_URL` required, `PORT`/`CACHE_TTL`/`CACHE_MAX_ENTRIES`/
  `CONNECT_TIMEOUT`/`MIGRATE_TIMEOUT` validated
  at config time — garbage fails before Listen, never mid-request.
  `BASE_URL` is optional and defaults to `http://localhost:<PORT>`. A malformed
value fails at `config.Load` — never at `Listen` — so the error stays attached
to its cause, and internal constants stay next to their owner until a real
deployment need promotes them to env vars.

## 8. Testing strategy (ADR-002, ADR-004)

All tests live in internal/tests, by PILLAR (not per file): acceptance/
exercises public behavior over hand-written fakes in milliseconds (no
Docker); e2e/ runs the real composition (real Postgres via one shared
testcontainer) through full HTTP flows. Entry only through the public
interface (HTTP in/out); no interaction-counting mocks and no mock
frameworks — hand-written fakes, behavior-only assertions. Input-shape
validation (is it JSON? is it a string?) is covered by the endpoint's
acceptance flows, never as separate unit suites.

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
  hexagonal (vocabulary superseded by ADR-004), principles over recipes,
  RFC 9457 errors.
- **ADR-002** — testing pillars: entry-point testing, port-only doubles,
  behavior-only assertions, fast feedback.
- **ADR-003** — centralized error handling (ProblemRenderer) + two-audience
  contract + slog JSON logging.
- **ADR-004** — repository layout standard v11: slices own entities/VOs/
  use cases/api/data; drivers & config; pillar tests in internal/tests.
- **ADR-005** — runtime and technical decisions: transport-neutral error
  taxonomy, fail-fast config, cache engine policy, Postgres runtime posture,
  URL-rule rationale.
