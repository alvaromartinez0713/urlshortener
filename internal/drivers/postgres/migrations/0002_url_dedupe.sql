-- 0002_url_dedupe: idempotent creation (S2). Applied by goose via postgres.RunMigrations.
--
-- long_url_canonical stores the dedup key of long_url: scheme and host in
-- lowercase, without a trailing slash when the path is exactly "/" (the
-- shortener's own normalization, see valueobjects.LongURL.Canonical).
-- The domain computes it; the database trusts what it is told.
--
-- UNIQUE INDEX urls_long_url_value_key on long_url_canonical is the race-safe
-- backstop of the check-first dedup: two concurrent saves of the same target
-- can both pass FindExisting, but only one insert survives the index. The
-- adapter maps its 23505 to shorten.ErrURLExists so the use case serves the
-- winner's mapping instead of failing.
--
-- Codes stay unique per row: a target can have exactly one code now, so
-- creation of an already-stored URL returns the existing mapping.

-- +goose Up
ALTER TABLE urls ADD COLUMN long_url_canonical TEXT NOT NULL;

CREATE UNIQUE INDEX urls_long_url_value_key ON urls (long_url_canonical);

-- +goose Down
-- For operators only: RunMigrations never runs downs.
DROP INDEX urls_long_url_value_key;
ALTER TABLE urls DROP COLUMN long_url_canonical;

-- +goose Up
-- S6: link lifecycle. expires_at bounds the link lifetime (NULL = never);
-- the redirect read path filters expired links before serving (410 Gone).
ALTER TABLE urls ADD COLUMN expires_at TIMESTAMPTZ NULL;
