CREATE TABLE IF NOT EXISTS personalized_insight_cache (
                                                          id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    insight_id UUID NOT NULL REFERENCES insights(id) ON DELETE CASCADE,
    company_id VARCHAR NOT NULL,
    user_id UUID NOT NULL,
    query_hash VARCHAR(16) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
    );

CREATE INDEX IF NOT EXISTS idx_personalized_lookup
    ON personalized_insight_cache (company_id, user_id, query_hash, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_personalized_prune
    ON personalized_insight_cache (company_id, user_id, created_at);
