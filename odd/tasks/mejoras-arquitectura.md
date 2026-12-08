# Mejoras de arquitectura y system design de urlshortener

Aprobación del usuario: "que le mejorarias... implementar todas en orden" — las 7 карточки de la tabla `mejoras-arquitectura`, por orden de prioridad.

## Specs

- **S1.** "`/healthz` es estático: no verifica Postgres; sin métricas (Prometheus) ni tracing" → "Readiness con `pgx.Pool.Ping`; endpoint `/metrics` con `prometheus/client_golang`".
  - S1.1 Liveness `/healthz` se queda estático (proceso vivo); se agrega `/readyz` que hace ping al pool y responde 503 cuando Postgres no responde.
  - S1.2 `/metrics` expone Prometheus: contador de redirects, cache hits/misses, latencias de handler.
- **S2.** "La misma URL larga puede generar múltiples códigos; sin deduplicación" → "Único por `long_url` (con on-conflict que devuelve el corto existente) para idempotencia natural".
- **S3.** "Escalado horizontal: cada réplica lleva su propia caché en memoria; invalidación y hit-rate tribal por réplica" → "Mantener el puerto `Cache` y agregar una implementación Redis; la interfaz ya está lista".
- **S4.** "Generación de códigos por secuencia de Postgres: serializa la escritura y produce códigos predecibles/enumerables" → "Códigos random base62 (`crypto/rand`) o rangos pre-asignados".
- **S5.** "Eviction de caché: barrido O(n) de todo el mapa cuando llena + desalojo aleatorio; contención de mutex global" → "lista LRU con `container/list`; o directamente delegar en Redis".
- **S6.** "Un link no caduca ni se desactiva; sin expiración, owners ni soft-delete" → "`expires_at` / `disabled_at` en la entity + filtro en el UC de redirect".
- **S7.** "Sin ownership ni cuota: cualquiera puede acortar URLs ilimitadamente (abuso, phishing)" → "Auth mínima (API key por usuario), rate limiting en middleware y cuota por owner".

## Tasks

| ID | Specs | Ruta | Estado
|----|-------|------|-------
| T1 | S1.1, S1.2 | inline | hecho (commit feat(observability))
| T2 | S2 | inline | hecho (commit feat(shorten), slice ~430 líneas: 2 commits de unidad)
| T3 | S3 (+S5 delegando en Redis) | inline | hecho (commit feat(cache))
| T4 | S4 | inline | hecho (commit feat(shorten): random base62)
| T5 | S5 (solo si S6 va inline local) | inline | retirada: delegada en Redis (S3)
| T6 | S6 | inline | hecho (commit feat(redirect): lifecycle)
| T7 | S7 | inline | hecho (commit feat(api): auth + rate limit)

Orden real: T1 (observabilidad, esfuerzo 1) → T2 (dedupe, 1) → T3/T5 (cache, 2) → T4 (códigos, 3) → T6 (ciclo de vida, 2) → T7 (auth, 3).

## Log

- L1. "que le mejorarias a este proyecto en cuanto arquitectura y system design de software" → se propusieron 7 mejoras en tabla `mejoras-arquitectura`; usuario las seleccionó todas y eligió "Implementar todas en orden".
