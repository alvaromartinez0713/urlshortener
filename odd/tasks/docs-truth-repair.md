# docs-truth-repair

Repair the design documentation of urlshortener so it testifies what the code
actually does (audit verdict: ~85-90% truthful), resolve broken promises, and
decide the code behaviors no document explains.

## Specs

Numbered specs quote the user's exact strings verbatim.

- S1: "es que siento que este proyecto esta muy desordenado y sucio tanto la
  documentacion como el codigo no concuerdan los diseños de arquitectura son
  extremadamente feos no tienen sentido es mero texto y la verdad me parece un
  proyecto perdido a menos que encontremos la forma de como arreglarlo o lo
  iniciamos de cero"
- S2 (decision): "Reparación completa" — "Docs re-escritas desde el código +
  diagrama + las promesas falsas resueltas (implementar o borrar) + código sin
  diseño decidido"
- S3: The alphabet duplication between shorten and redirect value objects is
  resolved per ADR-004's stated technique: slices keep their minimal models and
  an acceptance crosscheck test pins compatibility (implement the promised test).
- S4: Documentation contains no dead references: paths cited by ADRs and hld.md
  must exist in the tree.
- S5: hld.md states current vocabulary (Clean + Vertical Slice + tactical DDD);
  historical "hexagonal" wording inside ADRs stays as history (ADR-004 records
  the transition).
- S6: hld.md reliability claims match reality: validation problem detail may
  quote the user's own input; cache eviction cost described honestly.
- S7: Undocumented code behaviors get a design verdict: http.Server budgets +
  graceful shutdown, occurrence-id fallback, prod logging posture — documented
  or removed; unused Conflict kind removed (dead code under YAGNI, ADR-005).
- S8: Diagram matches the real tree (composition root cmd/api/main.go; no
  internal/app, no internal/platform).

## Tasks

- T1 — repo infrastructure (branch docs/truth-repair, this doc, todo): no commit — DONE (fc504a4 infra as side effect of T2)
- T2 — alphabet crosscheck acceptance test (S3): commit `test:` — DONE fc504a4 (mutation-verified)
- T3 — remove unused Conflict kind + its presenter mapping (S7): commit `refactor:` — DONE 7b72b1e
- T4 — prod level posture: restore documented access-log contract (S7): commit `fix:` — DONE fce00c9
- T5 — hld.md truth repair (S5, S6, S7): commit `docs:` — DONE (this commit)
- T6 — decisions.md repair (S4, S5, S7): pending
- T7 — diagram labels against real tree (S8): pending
- T8 — final verification sweep: pending

## Log

- L1 (user, verbatim): S1.
- L2: Read-only audit (gentle-ai-explore) quantified docs-vs-code truth: ~85-90%
  load-bearing; discrepancies with path:line evidence recorded in session and
  Enram memory (urlshortener-docs-code-audit). User chose repair over restart (S2).
- L3: ADRs are historical records: their "hexagonal" wording stays; hld.md and
  decision index carry the current vocabulary (decided with user's correction:
  "es clean architecture mas vertical slice").
- L4: T4 decision detail — the documented access-log contract (hld §7 +
  ADR-003 make the per-request INFO line load-bearing) wins over the
  undocumented prod WARN call; SetWarnLevel removed as dead code. No new
  LOG_LEVEL knob: ADR-005 promotes extras only on real deployment need.
- L5: Auditor false positive recorded: the "raw input echoed in 422" claim is
  false. KindOf returns the Kinded error itself, so Problem detail is the
  fixed schema text; the wrapped error quoting raw input travels only to
  logs. TestInvalidURLInputs pins this. hld §5 promised sentence stays.
- L6: T5 detail — hld §6 eviction wording now matches the engine (sweep only
  at cap, expiry lazy, one random live entry evicted); §7 gained HTTP socket
  budgets + graceful shutdown and the problem-instance fallback.
