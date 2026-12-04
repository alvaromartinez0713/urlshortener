# Documentation quality: doc-usable comments only

Reduce code comments across the repository to documentation that a doc
tool can consume as API documentation (package docs, exported
declarations, public contracts), and move the prose that matters into
`docs/`.

## Specs

S1: "quiero que limpies todo el proyecto de todos esos comentarios, dejar
    solo comentarios que se puedan usar para aplicaciones que tomen los
    comentarios como documentacion el resto me parece innecesario"
    — keep ONLY comments a documentation generator (godoc/pkg.go.dev)
    would surface usefully: package doc comment, exported type/func/
    const/var docs, and short contract statements a caller must know.
S2: "prefiero que mejores la documentacion que hay en docs" — the
    rationale, trade-offs, and design essays removed from code must live
    in docs/ (decisions.md, hld.md), not vanish if they carry value.
S3: Already-established precept: no process references (task ids, spec
    ids, "created in", work narration) anywhere in code comments.
S4: Zero behavior change: build, vet, and the full pillar suite must stay
    green; no code, identifiers, or strings change — comments only.
S5: Do not gut meaning: a comment explaining a non-obvious public
    contract or an unavoidable gotcha stays, tightened.

## Tasks

T1 S1-S5: sweep internal/config, internal/errors, internal/drivers, cmd
T2 S1-S5: sweep internal/api, internal/shorten, internal/redirect
T3 S1-S5: sweep internal/tests
T4 S2: consolidate removed rationale into docs/decisions.md + docs/hld.md
T5 S1-S5: verify: build, vet, gofmt, acceptance + e2e green

## Log

L1: "quiero que limpies todo el proyecto de todos esos comentarios, dejar
    solo comentarios que se puedan usar para aplicaciones que tomen los
    comentarios como documentacion el resto me parece innecesario,
    prefiero que mejores la documentacion que hay en docs"
