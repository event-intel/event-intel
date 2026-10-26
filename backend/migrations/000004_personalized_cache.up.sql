CREATE TABLE IF NOT EXISTS personalized_insight_cache (
                                                          id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    insight_id UUID NOT NULL REFERENCES insights(id) ON DELETE CASCADE,
    company_id VARCHAR NOT NULL,
    user_id UUID NOT NULL,
    query_hash VARCHAR(16) NOT NULL,
    position INTEGER NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
    );

ALTER TABLE personalized_insight_cache
    ADD COLUMN IF NOT EXISTS position INTEGER;

WITH ranked AS (
    SELECT id,
           ROW_NUMBER() OVER (
               PARTITION BY company_id, user_id, query_hash
               ORDER BY created_at ASC, id ASC
           ) - 1 AS position
    FROM personalized_insight_cache
    WHERE position IS NULL
)
UPDATE personalized_insight_cache AS cache
SET position = ranked.position
FROM ranked
WHERE cache.id = ranked.id;

ALTER TABLE personalized_insight_cache
    ALTER COLUMN position SET NOT NULL;

DROP INDEX IF EXISTS idx_personalized_lookup;
CREATE INDEX IF NOT EXISTS idx_personalized_lookup
    ON personalized_insight_cache (company_id, user_id, query_hash, position);

CREATE UNIQUE INDEX IF NOT EXISTS uq_personalized_position
    ON personalized_insight_cache (company_id, user_id, query_hash, position);

DROP INDEX IF EXISTS idx_personalized_prune;
CREATE INDEX idx_personalized_prune
    ON personalized_insight_cache (company_id, user_id, query_hash, position);
