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

- T1 — repo infrastructure (branch docs/truth-repair, this doc, todo): no commit
- T2 — alphabet crosscheck acceptance test (S3): commit `test:`
- T3 — remove unused Conflict kind + its presenter mapping (S7): commit `refactor:`
- T4 — prod level posture: restore documented access-log contract or document
  current behavior deliberately (S7): commit `fix:`/`docs:`
- T5 — hld.md truth repair: intro vocabulary, crosscheck sentence, raw-input
  claim, eviction honesty, server budgets + occurrence id note (S5, S6, S7):
  commit `docs:`
- T6 — decisions.md repair: ADR-002 dead file refs, ADR-003 httpx refs, ADR-002
  sanctioned lookup-count exception, ADR-005 additions (S4, S5, S7): commit `docs:`
- T7 — diagram labels against real tree (S8): commit `docs:`
- T8 — final verification sweep: dead-reference grep clean, build + vet +
  acceptance suite green, e2e status reported honestly (all): no commit

## Log

- L1 (user, verbatim): S1.
- L2: Read-only audit (gentle-ai-explore) quantified docs-vs-code truth: ~85-90%
  load-bearing; discrepancies with path:line evidence recorded in session and
  Enram memory (urlshortener-docs-code-audit). User chose repair over restart (S2).
- L3: ADRs are historical records: their "hexagonal" wording stays; hld.md and
  decision index carry the current vocabulary (decided with user's correction:
  "es clean architecture mas vertical slice").
