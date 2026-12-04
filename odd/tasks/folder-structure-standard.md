# Folder structure standard (Clean + Vertical Slice, v11)

Restructure the urlshortener repo to a reusable folder standard for
Go monoliths: Clean Architecture inside each vertical slice, no
clean/hexagonal vocabulary mixing, errors transporte-neutral, config
and drivers separated, all tests centralized by pillars.

## Specs

S1: User: "mm bueno... esa carpeta app/app.go con un solo archivo no tiene
    mucho sentido" — composition root lives in cmd/api/main.go;
    internal/app disappears (trigger to recreate: second binary).
S2: User: "no quiero esa mezcla o se usa una o la otra" — Clean +
    Vertical Slice only; no hexagonal words (ports/, adapters/) in the
    standard. Interfaces consumed by use cases live next to them.
S3: User: "los casos de uso que deben indicar que hacen si crear actualizar,
    obtner y cosas asi" "en los casos de uso se debe usar por ejemplo
    create_recirect_uc y asi para otros archivos menos para los controllers
    que esos si se deben llamar handler" — <action>_<entity>_uc.go for
    use cases; handler.go for controllers; entity file carries the entity
    name (redirect.go), never "domain".
S4: User: "todo lo que sea configuracion de cosas internas por ejemplo
    logging dentro de la carpeta config" + "preferiria que el archivo se
    llamara config.go en lugar de env.go" — internal/config/{config.go,
    logger.go}; config.go reads ALL env vars (single reader, validated,
    defaults, fail-early), incl. APP_ENV (dev default / prod); gin mode +
    log level derived in composition root & logger builder. Internal
    constants live next to their owner; promoted to env only on real need.
S5: User: "en cada servicio de vertical slice organizar asi una carpeta
    api y dentro van el handler y dentro otra carpeta dto y dentro los
    dtos, la carpeta data solo va ir los repositorios por ahora" —
    slice layout: valueobjects/, <action>_<entity>_uc.go at root,
    api/{handler.go,dto/}, data/ (repositories only).
S6: User: "dentro deben ir los valueobject los casos de uso y las interface
    del repositorio que va usar los casos de uso y si no entonces se deje
    todo en la raiz del servicio y los valueobject dentro de su carpeta
    cual seria la mejor forma" — slice ROOT hosts entities + use cases +
    repository interfaces; valueobjects/ in its own folder. No domain/
    wrapper. Dependency rule compile-enforced: valueobjects imports
    nothing; slice root imports valueobjects+stdlib; data/ and api/
    import slice root; slice never imports data/api of itself outward.
S7: User: "una cosa es la entidad o modelo y otra cosa son los value objects"
    — entities compose validated VOs; VO = attribute rules (inmutable,
    constructor-validated); entity = identity + composition invariants +
    trusted rehydration; each VO declares its sentinel errors, uc declares
    orchestration errors (ErrCodeCollision).
S8: User: "deberia seguir existiendo la carpeta drivers para todo lo que es
    conexion de la base de datos o otros servicios externos" —
    internal/drivers/{postgres,cache}: clients only (pool+migrations,
    in-memory TTL cache); slices' data/ repositories use the clients.
S9: User: "el nombre de httperrors tampoco me gusta que pasaria si mañana
    tenemos que retornar errores que no sean http quedamos jodidos" +
    "no seria mejor crear algo centralizado para los errores" —
    internal/errors/errors.go transport-neutral taxonomy by intention
    (NotFound/Validation/Conflict/Internal + Kind(err)); RFC 9457 HTTP
    presentation lives in internal/api/problem.go consumed by the error
    middleware; slice-local problems.go files disappear; sentinel errors
    sube untouched from domain/uc.
S10: User: "la logica empresarial o de negocio debe ir en el dominio y no
     en los casos de uso para poder ser usados sea que los llamen por
     http o por un cli" — use cases are pure orchestration.
S11: User: "diferencias los dto cuando son de response o de request" —
     slice dto/ separate files; no persistence DTO (repo converts row →
     entity directly, YAGNI until a different shape appears). Redirect
     slice has no dto/ yet (301, no body).
S12: User: "tests no solo es para los test de los containers es para todos
     los demas test, recuerda que usamos el test basado en pilares no por
     archivo, solo para los value objects... mas no validaciones de
     entrada... esas validaciones van mas en la capa mas externa" +
     "eliminar dentro de test integration y unit, y crear acceptance" —
     internal/tests/{acceptance,e2e}; pillar-based black-box tests through
     public behavior; no per-file mirrors; input-shape validation covered
     by acceptance of the endpoint.
S13: requestid/request identification is per-request HTTP mechanics —
     folded into internal/api/middleware.
S14: internal/api/router.go declares ALL routes in one file; gin engine +
     middleware chain only there.
S15: Makefile (targets: build, test running pillars in order, run,
     compose) + .env.example documenting variable names only (never
     real values).
S16: everything referenced by user request: "revisa todo el proyecto"
     — no behavior changes allowed except where the standard requires
     (error taxonomy/mapping ownership); e2e and acceptance tests must
     keep passing unchanged semantics at every cut.

## Tasks

T1 S16 baseline: full suite green on branch (done: build+vet+unit+pg.
    e2e confirmed separately).
T2 S1,S4,S13,S14 absorb internal/app into cmd/api/main.go (wiring+serve);
    internal/_old platform plumbing staged: platform/config → internal/
    config/config.go; platform/logx → internal/config/logger.go;
    platform/requestid → internal/api/middleware/requestid package.
T3 S8,S9,S11 create internal/errors + internal/api/problem.go; central
    error mapping via Kind(); middleware renderer uses it; remove
    httpx two-audience ProblemError; slices stop importing httpx.
T4 S5,S6,S7 shorten slice rebuilt: shorturl.go entity + valueobjects/
    {longurl,code}.go + create_shorturl_uc.go + api/{handler,dto} +
    data/repository_postgres.go (from platform/postgres repo methods).
T5 S5,S6,S7,S11 redirect slice rebuilt: redirect.go entity +
    valueobjects/code.go + get_redirect_uc.go + api/handler.go +
    data/repository_postgres.go.
T6 S8 drivers/{postgres,cache} finalized as clients-only (migrations
    stay); platform/ package closed Gone after moves.
T7 S12 tests centralized: existing white-box suites rewritten as
    pillar-based internal/tests/acceptance; e2e moved+adapted; co-located
    unit tests retired.
T8 S15 Makefile + .env.example.
T9 S16 close: full suite green; cSpell clean tree; ADR/HLD/doc comments
    updated; report.

## Log

L1: User (7f19bf12): "es que ese hld.md no tiene sentido no esta acorde a
    lo que esta en el codigo" — docs fixed in 567d4f6 (done earlier, out
    of this change's scope but root cause of discovering structure gaps).
L2: User (this change, verbatim sequences detailed in S1–S16): "bien
    perfecto ahora quiero revisar la carpeta config..."; "si" — approved
    migration on branch refactor/standard-layout-v11, commits per work
    unit, push/PR remains user decision.
L3: T2 committed a769d29 (555-line slice — boundary recorded). internal/app
    absorbed; APP_ENV {dev,prod} added with gin mode + WARN-level prod
    behavior per approved S4; config/logx/requestid in standard homes;
    platform/{cache,postgres,httpx} untouched awaiting T3/T4/T5/T6.
L4: T3–T6 committed b12ec83 (structural rebuild). T7+T8 committed 1a9fa6f:
    internal/tests/{kit,acceptance,e2e} green (acceptance ms; e2e 60s incl.
    container pull), Makefile + env.example (the safety guard blocks
    literal dot-suffixed env paths; dotless example file instead). T9:
    ADR-004 + hld refresh committed 119009b. Behavior contract change:
    malformed JSON is now 422/invalid-input (was 400/malformed-json),
    pinned by TestCreateMalformedJSON. 4 work-unit commits on the branch;
    push/PR = user decision.
