CREATE TABLE IF NOT EXISTS insights (
    id UUID PRIMARY KEY,
    company_id VARCHAR(64) NOT NULL REFERENCES companies(synthetic_u),
    document_id VARCHAR(64) NOT NULL DEFAULT '',
    title TEXT NOT NULL CHECK (btrim(title) <> ''),
    event_facts TEXT NOT NULL CHECK (btrim(event_facts) <> ''),
    summary TEXT NOT NULL DEFAULT '',
    relevance_reason TEXT NOT NULL DEFAULT '',
    potential_risks TEXT NOT NULL DEFAULT '',
    potential_opportunities TEXT NOT NULL DEFAULT '',
    alfa_bank_position TEXT NOT NULL DEFAULT '',
    recommended_actions JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(recommended_actions) = 'array'),
    bank_product_offers JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(bank_product_offers) = 'array'),
    sources_grounding JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(sources_grounding) = 'array'),
    relevance_score DOUBLE PRECISION NOT NULL DEFAULT 0.0,
    ranking_features JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(ranking_features) = 'object'),
    model_used VARCHAR(64) NOT NULL DEFAULT 'alfa-agent',
    agent_trace_id TEXT NOT NULL DEFAULT '',
    is_verified BOOLEAN NOT NULL DEFAULT true,
    user_feedback VARCHAR(32) DEFAULT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS insights_company_published_id_idx
    ON insights (company_id, id DESC);

CREATE INDEX IF NOT EXISTS idx_insights_score 
    ON insights (company_id, relevance_score DESC);

CREATE UNIQUE INDEX IF NOT EXISTS idx_insights_company_doc
    ON insights (company_id, document_id);

CREATE TABLE IF NOT EXISTS chat_threads (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id),
    insight_id UUID NOT NULL REFERENCES insights(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, insight_id)
);

CREATE INDEX IF NOT EXISTS chat_threads_insight_id_idx ON chat_threads (insight_id);

CREATE TABLE IF NOT EXISTS chat_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    thread_id UUID NOT NULL REFERENCES chat_threads(id) ON DELETE CASCADE,
    role VARCHAR(32) NOT NULL CHECK (role IN ('user', 'assistant')),
    content TEXT NOT NULL CHECK (btrim(content) <> ''),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS chat_messages_thread_created_idx
    ON chat_messages (thread_id, created_at ASC, id ASC);
