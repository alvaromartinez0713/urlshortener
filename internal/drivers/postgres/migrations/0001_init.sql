-- 0001_init: initial data model (S6). Applied by goose via postgres.RunMigrations.
--
-- urls maps a short code to its target. Column notes:
--   id:         opaque row identity (BIGINT GENERATED ALWAYS AS IDENTITY,
--               the modern bigserial spelling — the two cannot be combined:
--               BIGSERIAL already carries a default, SQLSTATE 42601). It is
--               NOT a code source anymore: since S4 codes are random base62
--               drawn by internal/drivers/codegen, and the old nextval-based
--               generator was removed.
--   code:       random base62 (S4). UNIQUE is the collision source of
--               truth; the constraint name is urls_code_key (Postgres
--               default), matched by the adapter when mapping 23505 to
--               shorten.ErrCodeCollision.
--   long_url:   the validated target (validation happened in the domain,
--               S7 — the database trusts what it is told).
--   long_url_canonical: added by 0002 for dedup (S2).
--   created_at: DB-defaulted timestamp; the domain imports no clock (S5.1).

-- +goose Up
CREATE TABLE urls (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code       TEXT        NOT NULL UNIQUE,
    long_url   TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
-- For operators only: RunMigrations never runs downs. It exists so a
-- deployment can be rolled back deliberately with `goose down`.
DROP TABLE urls;
