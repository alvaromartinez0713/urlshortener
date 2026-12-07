# Architecture Decision Records

Decision records for the URL shortener. One file, one record per decision that
merits it: stack, architecture, or contract changes with a lasting why. Small
routine choices stay in code comments and PR descriptions.

| ADR     | Title                                          | Status   | Date       |
| ------- | ---------------------------------------------- | -------- | ---------- |
| ADR-001 | Stack and architecture of the URL shortener v1 | Accepted | 2026-11-03 |
| ADR-002 | Testing pillars and conventions | Accepted | 2026-11-03 |
| ADR-003 | Centralized error handling and structured logging | Accepted | 2026-11-04 |
| ADR-004 | Repository layout standard v11 (Clean + Vertical Slice) | Accepted | 2026-12-03 |
| ADR-005 | Runtime and technical design decisions | Accepted | 2026-12-04 |
| ADR-006 | Clean Architecture ringing: input ports, log-wrapper ownership, ring map | Accepted | 2026-12-07 |

## ADR-001: Stack and architecture of the URL shortener v1

Status: Accepted — 2026-11-03

### Context

Learning project and first rung of a ladder: urlshortener → rate limiter →
chat → feed → AI-native. The goal is not the product but practicing VSA,
tactical DDD, and hexagonal architecture on a small system where the whole
design fits in one head (Specs S1–S8, Log L1–L6 of `odd/tasks/urlshortener-mvp.md`).

### Decisions

- **Go + Gin** (S1, L3). User preference ("me gusta más Gin"; chi rejected) plus
  ecosystem fit. The router is a delivery detail behind the hexagon — swapping
  it must not touch the core.
- **PostgreSQL** as the only datastore (S1, S6). One table (`urls`) is the
  source of truth; the unique index on `code` is the collision arbiter (S3).
- **Monolith first** (S4, L6). One Go binary, one process, one Postgres.
  Scaling path: the service is stateless, so scale out is horizontal
  replication of the binary; Redis (caching) and analytics are not separate
  units (it.2/it.3 stay inside the monolith) and only split out on a justified
  trigger.
- **Vertical Slice Architecture** (S5.4, L4). Code is navigated by business
  capability (`internal/shorten`, `internal/redirect`); a new feature is a new
  slice, existing slices stay untouched.
- **Tactical DDD, rich domain** (S7, L4). `NewShortURL` validates the target
  URL and assigns the code in the constructor; no anemic structs, no business
  logic in handlers or repositories.
- **Hexagonal, dependency rule absolute** (S5.1–S5.3, L4, L5). The core imports
  nothing external: no Gin, no pgx, no SQL, no system clock. Every external
  interaction crosses a core-owned port (`Repository`, `CodeGenerator`, `Finder`).
  Adapters are dumb translators; all business decisions live in the domain or
  use cases.
- **Principles over recipes** (L5). No architecture is followed to the letter;
  what is enforced are its load-bearing principles. Success test for every
  decision is the 5-point contract of S5: (1) absolute dependency rule,
  (2) every external interaction through a core-owned port, (3) dumb-adapter
  translators, (4) boundaries by business capability, (5) core tests run
  without Docker/network/framework; only sociable adapter tests need real
  Postgres (testcontainers). In practice: "can I change or replace this
  without pain?"
- **Errors as RFC 9457 problem details** (S8). API errors are JSON problem
  documents; no panics reach users; unknown routes return 404 JSON.
- **Base62 codes from the database sequence, collision retry bounded at 3**
  (S3). On a unique-index collision the use case consumes a fresh sequence
  value and retries; exhausting the bound is a 500.

### Consequences and trade-offs

- **301 is permanent** (S2). Codes are immutable in v1, so a cached 301 is
  correct. Mutable codes later would require 302 or cache-busting.
- **Sequence gaps are accepted.** Codes are opaque; gap-free allocation is not
  a goal and would couple the generator to transactional locking.
- **Sociable tests need Docker** (S5.5). Core unit tests stay pure, but adapter
  tests via testcontainers make Docker a CI dependency.
- **Deliberate YAGNI (S2, L2):** no cache, no analytics, no auth in v1. Each
  stays out until a measured trigger justifies it.

### References

- `odd/tasks/urlshortener-mvp.md` (Specs S1–S8, Log L1–L6)
- `docs/architecture.excalidraw` (and `architecture-preview.png`)

## ADR-002: Testing pillars and conventions

Status: Accepted — 2026-11-03

### Context

The hexagonal core of ADR-001 promised that core tests run without Docker,
network, or frameworks (S5.5), and the user made fast test feedback a standing
principle: "los tests se deben ejecutar lo más rápido posible" (Spec S12, Log
L10). Early use-case tests asserted interaction counts (`gen.calls`,
`finder.calls`) — white-box spies that pin HOW the core talks to its ports
instead of WHAT it produces, and that break on any faithful refactor. The
conventions were applied in T10 and are recorded here so they survive future
slices.

### Decisions

- **Testing trophy, applied to hexagonal.** Most tests are fast unit/slice
  tests over the core; a thin layer of sociable e2e tests exercises real
  adapters. No test pyramid of many slow end-to-end tests.
- **Entry points only.** Slice tests enter through a public entry point: the
  handler (HTTP: request in, status + body out) or the use case (public
  method). The domain is tested via its public API (`NewShortURL`,
  `Base62Encode`). No test reaches into unexported state.
- **Doubles are only implementations of core-owned ports.** Hand-written
  fakes (`fakeRepo`, `fakeSequences`, `fakeFinder`), deterministic through
  their configured INPUTS. No mock frameworks, ever.
- **Mocking own collaborators is forbidden.** The core's ports belong to the
  core; a fake implementation states behavior, a mock states expectations.
- **Behavior-only assertions.** Assert the observable outcome: final code,
  final error (via `errors.Is`), the value returned through the port, zero
  persistence on rejection. No interaction counting where the count is not
  the contract itself. Fakes model their limits through inputs — e.g. a
  sequence source that holds exactly `maxCodeAttempts` values and then
  errors, instead of a spy that counts calls (S12, T10).
- **Fast feedback (S12, L10).** Core packages (`shorturl`, use cases, httpx,
  api) run with no Docker and finish in milliseconds. Container-based
  packages share ONE Postgres testcontainer across their tests, with
  per-test data isolation, so wall-clock feedback stays minimal (lands in
  T11).
- **Sociable e2e with real Postgres** via testcontainers (S5.5): handler →
  use case → domain → real repository, one slow-but-real check per slice.

### Consequences and trade-offs

- **Refactors stay free.** Behavior-only tests do not pin call sequences;
  reordering internal calls (as long as observable behavior holds) keeps the
  suite green.
- **The fast path is still provable.** "The port is not reached" is asserted
  by configuring the fake to succeed if reached and asserting the use case's
  error wins — behavior, not a counter.
- **Fakes are small, maintained code.** Hand-written doubles cost a little
  upkeep per port; this is accepted in exchange for zero mock-framework
  dependencies and total determinism.
- **CI still needs Docker** for the sociable e2e tests (inherited from
  ADR-001); core packages do not.

### References

- `odd/tasks/urlshortener-mvp.md` (Spec S5.5, S12; Log L10; tasks T10, T11)
- ADR-001 (hexagonal ports and the S5.5 testing contract)
- `internal/tests/acceptance/` (pillar tests; hand-written fakes in
  `internal/tests/kit/` — the pre-v11 co-located usecase tests moved there,
  as ADR-004 records)

## Note added by the docs-truth-repair pass

**Count-as-contract clarification.** The hand-written fakes expose call
logs and counters; the pillar tests read them only where the count is
itself the documented contract: the collision bound (3 sequence draws,
then 500 — ADR-001), the impossible-code guard (zero read-path calls),
and cache-first reads (zero Finder calls on a hit). This is the
"no interaction counting where the count is not the contract itself"
clause applied, not an exception to it; counters as generic interaction
witnesses remain forbidden.

## ADR-003: Centralized error handling and structured logging

Status: Accepted — 2026-11-04

### Context

The T7 quality review left every handler rendering its own problems and logging
nothing: whether an error reached the logs depended on each handler remembering
to do it, and nothing prevented internal error text from leaking into a
response. The user made both concerns explicit (Spec S13, Log L12): "que se
debe mostrar al usuario final y que se debe loggear para que el equipo entienda
los errores y el usuario final solo ve un mensaje bien mapeado". There are two
audiences for every failure — the user, who needs a mapped, safe message, and
the team, who needs the full internal chain plus request context — and the two
must never be conflated.

### Decisions

- **One choke point: an error middleware renders and logs every failure**
  (S13). Handlers attach errors via gin's `c.Error()` with an
  `httpx.ProblemError` and return — they contain no error rendering and no
  error logging. `internal/api/middleware.ProblemRenderer` (formerly the ErrorHandler of the
pre-S32 split; record S32) is the single place
  that renders error responses and emits error records, so a handler cannot
  forget to log, and nothing can leak internals by accident. Success bodies
  (201 JSON, 301 redirect) remain the only responses handlers write.
- **Two-audiences contract in `httpx.ProblemError`** (S13). It wraps the
  ready-to-render RFC 9457 `Problem` plus the original `cause`. Its `Error()`
  is the user-safe mapped detail — the only text that can ever reach the
  response. The internal chain travels solely via `Unwrap()` and reaches only
  the logs. Slice-local `problemFor` mappings keep their per-slice error
  semantics (S9, S5.4) and now return `*httpx.ProblemError`.
- **Error taxonomy: client-class (4xx) is WARN, infrastructure (5xx) is
  ERROR** (S13). A 4xx is expected traffic (bad input, unknown code): useful
  at WARN, not an incident. A 5xx is a broken dependency or bug: ERROR. Plain
  (non-Problem) errors of unknown provenance are ERROR and render the generic
  500 problem — when we cannot vouch for what an error contains, the user
  gets nothing internal.
- **Log fields: method, path, status, mapped detail, full cause chain.** The
  chain is unwrapped layer by layer (not `fmt %v`, which prints only the
  outermost message), so `ProblemError detail: domain error: pgx error` is all
  visible at the error site. If a response was already written (an error
  attached after `c.Redirect`), the middleware logs but never double-renders.
- **`log/slog` with a JSON handler over stdout** (S13). Standard library:
  structured, one record per line, zero new dependencies. JSON over text
  because these records are for machines and aggregators first (`jq`-able
  without parsing prose); humans read them through tools, not the raw stream.
  The `*slog.Logger` is constructed in the composition root and injected via
  `api.NewRouter(logger)` — logging config is deployment plumbing, like the
  database URL. `gin.Logger()` is replaced by `middleware.RequestLogger` (one
  INFO line per request: method, path, status, latency, client IP);
  `gin.Recovery()` is kept as the OUTERMOST panic barrier — a panic becomes a
  500 and a stack trace in Recovery's own log before any other middleware
  inspects the request (Recovery never attaches a `c.Error`).
- **Middleware order: Recovery → RequestID → RequestLogger →
  ProblemRenderer, outermost first** (live-smoke reorder, Log L13).
  Recovery must contain panics before anyone else looks. RequestID resolves
  the correlation id so everything beneath sees it. RequestLogger sits
  OUTSIDE the error middleware so its INFO line is written AFTER the response
  is finalized and records the FINAL status of every request (an error
  response logged as 200 would make the access log useless). ProblemRenderer
  is INNERMOST as the single error choke point: it sees every error attached
  by the handlers it wraps and logs the full cause chain before the access
  line is written. NoRoute writes its 404 problem directly — there is nothing
  to classify, so no double render.
- **Middleware lives in `internal/api/middleware`** (a subpackage of the api
  layer). Slice-internal tests (`package shorten`) wire the real
  `ProblemRenderer` into their test routers; a subpackage keeps that legal
  without an import cycle (the `api` package imports the slices).

### Consequences and trade-offs

- **Handlers cannot forget to log or leak.** The choke point enforces the
  contract structurally; the cost is one indirection when reading a handler
  (the response for an error lives in the middleware, not the handler).
- **Mapped details are user-safe by review, not by construction.**
  `problemFor` chooses the detail string; a careless future mapping could put
  internals in `Problem.Detail`. The middleware cannot catch that — it is a
  slice-review responsibility (S9's single-mapping-per-slice rule keeps the
  surface small).
- **Panics keep gin.Recovery's bodyless 500.** Recovery answers 500 with no
  JSON body; upgrading that to a problem document would mean replacing
  Recovery — deliberately out of scope for v1 (S8's bar is "no panics reach
  users", which Recovery meets).
- **Gin's `c.Errors` becomes the handler↔middleware contract.** It is
  framework-coupled by design: error attachment is transport concern,
  exactly where Gin belongs (S5.1).

### References

- `odd/tasks/urlshortener-mvp.md` (Spec S13, S8, S9; Log L12; task T12)
- ADR-001 (hexagonal boundary: middleware is adapter-side), ADR-002
  (behavior-only tests for the middleware contract)
- `internal/api/middleware/problem_renderer.go` (the choke point; the
  pre-S32 single `middleware.go` was split into `requestid.go`,
  `request_logger.go`, `problem_renderer.go`)
- `internal/api/presenter/problem.go` and the transport-neutral taxonomy
  in `internal/errors` — the two-audiences contract of this ADR as it
  lives post-v11; the original `internal/platform/httpx/problemerror.go`
  wrapper was retired, and ADR-004 records the migration

## ADR-004: Repository layout standard v11 (Clean + Vertical Slice)

Status: Accepted — 2026-12-03

### Context

The pre-v11 tree mixed vocabulary (hexagonal "ports"/"adapters" next to
Clean talk), hosted business rules across shared packages
(internal/shorturl), scattered per-slice problem mappings, and kept the
composition root in a one-file internal/app. The layout made it possible
for the compiler to approve core→transport imports without anyone noticing.

### Decision

Standard v11, applied to the whole repo and reusable as the template for
the next projects on the ladder:

- The composition root lives in cmd/<bin>/main.go (internal/app returns
  only when a second binary exists).
- Each vertical slice owns its world: valueobjects/ (attribute rules),
  the slice root hosts the entity + <action>_<entity>_uc.go use case with
  the interfaces it consumes, api/ (handler + dto/) as the HTTP
  presentation, data/ (repositories only) over drivers/ clients.
- The dependency rule is compile-enforced: valueobjects imports nobody;
  the slice root imports valueobjects + stdlib; api/ and data/ import the
  root (an inverted import is an import cycle: it does not build).
- Entity vs value object: VOs carry attribute rules validated by
  constructor; entities compose VOs and enforce only composition
  invariants; use cases orchestrate and decide nothing about rules.
- Errors are transport-neutral: internal/errors classifies by intention
  (KindOf); the RFC 9457 HTTP presentation is api/presenter's concern
  (ProblemFor is the single error→HTTP mapping). Slice-local problem
  mappings and httpx are gone.
- drivers/ = technology clients only (postgres pool, cache engines);
  config/ = the deployment contract (APP_ENV, env vars, logger factory).
- All tests live in internal/tests by pillar: acceptance (public
  behavior over fakes, fast) and e2e (real composition over a shared
  testcontainer).

### Consequences and trade-offs

- Cross-slice coupling is forbidden by construction: redirect no longer
  imports shorten's model (each slice owns the minimal model it uses);
  the shared alphabet predicate is pinned by the acceptance crosscheck.
- Co-located unit tests are replaced by pillar tests in internal/tests/
  (deliberate, black-box): refactoring no longer keeps tests on the
  same screen; the suite's speed pyramid and single entry (make test)
  compensate.
- Migration cut: malformed JSON answered 400/malformed-json before; it
  now arrives as Validation kindness → 422/invalid-input (coherent
  input-validation contract, pinned by TestCreateMalformedJSON).

### References

- odd/tasks/folder-structure-standard.md (specs S1–S16, Log)

## ADR-005: Runtime and technical design decisions

Status: Accepted — 2026-12-04

### Context

Several load-bearing "why" notes lived only as comments next to the code they
explained: the error taxonomy split, the config fail-fast contract, the
read-cache engine policy, the Postgres runtime posture, and the URL attribute
rules. Recorded here so the rationale survives the comment sweep and future
refactors; none of these change the stack or the architecture of ADR-001 and
ADR-004.

### Decisions

- **The error taxonomy is transport-neutral.** An intent (`Validation`,
  `NotFound`, `Internal`, …) maps to an HTTP status, a CLI exit code, or a
  gRPC code. That is why classification lives alone in `internal/errors`,
  apart from the RFC 9457 presentation the api layer owns.
- **Configuration fails early.** A malformed value fails at `config.Load`,
  never at `Listen`, so the failure stays attached to its cause. Internal
  constants stay next to their owner; a value is promoted to an env var only
  when a deployment actually needs to vary it.
- **The read cache is a plain map + Mutex, never `sync.Map`.** The
  whole-cap eviction sweep needs whole-map exclusion, which `sync.Map` has
  no primitive for. Sizes clamp instead of erroring at construction: the env
  reader already rejects bad knobs, and a best-effort accelerator must never
  be able to break redirect construction. Expiry is lazy — no background
  sweeper. Eviction under the cap is random: O(1) with no per-entry
  metadata, and a hot eviction costs one extra Finder hit; the eviction
  candidate is reached via one whole-map sweep of expired entries that
  runs only when a fresh key lands at the cap (wording aligned with
  hld §6 during the docs-truth-repair pass). Only positive
  results are cached; negative caching stays out of scope.
- **Postgres runtime posture.** `statement_timeout` is set as a server-side
  runtime parameter on every connection (10s, far above any legitimate
  single-row query). Startup phases get separate budgets — connect and
  migrations each have their own deadline, so a slow connect must not
  starve migrations. Migrations are fresh-database semantics only: no
  compatibility path exists for the older hand-rolled schema table.
- **URL attribute rules carry security rationale.** Userinfo is rejected
  because it deceives the viewer about the real destination; the scheme
  allow-list blocks `javascript:`/`data:`, the classic phishing vector for a
  redirector; whitespace trimming is input hygiene, not URL semantics.

### Consequences

- The cache is best-effort by construction: its engine cannot fail wiring,
  and a degraded cache degrades performance only.
- A pre-goose database must be rebuilt, not patched in place.
- Promoting a constant to an env var is a config-contract change and is
  reviewed as one.

## ADR-006: Clean Architecture ringing: input ports, log-wrapper ownership, ring map

Status: Accepted — 2026-12-07

### Context

A project-ownership review found the dependency rules already held (use
cases depend on slice-owned output ports; pgx/gin/slog live only in
outer rings; main.go is the sole composition root), but three
deviations from strict Clean Architecture remained:

1. HTTP handlers depended on the concrete `*shorten.UseCase` /
   `*redirect.UseCase` structs — the input-port half of the dependency
   inversion was missing.
2. `internal/config` (the outermost ring, single env reader) owned the
   request-id log wrapper, an inner-ring concern: `config` imported
   `api/requestctx` and carried runtime behavior.
3. The package→ring mapping existed only in reviewers' heads: Clean
   rings are import directions, invisible in a vertically-cut tree, so
   every audit had to re-derive them from imports.

### Decision

- **Input ports per slice.** `shorten.Creator` and `redirect.Resolver`
  are defined next to their use cases; handlers depend on the
  interfaces, completing both halves of the inversion at the crossing
  ring.
- **Knobs-only config.** `internal/config` reads and validates the
  environment; the request-id log wrapper moved to
  `api/requestctx/logwrap.go`, beside the context keys it reads. The
  orphaned `LevelVar` (no mutator since WARN suppression was removed)
  was dropped per YAGNI — no speculative LOG_LEVEL knob.
- **Ring map as documentation.** hld §3 now carries the authoritative
  package→ring table, keeping Clean Architecture explicit for future
  audits instead of re-deriving it from imports each time.

### Consequences

- Both port kinds are now symmetric: tests can fake `Creator`/`Resolver`
  exactly like `Repository`/`Finder`/`Cache`.
- `slog` remains adapter-ring only; entities and use cases still log
  nothing.
- The ring map is a contract: package moves that change ring membership
  must update the table in the same change.
