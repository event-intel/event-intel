

CREATE TABLE IF NOT EXISTS insights (
    id UUID PRIMARY KEY,
    company_id VARCHAR(64) NOT NULL REFERENCES companies(synthetic_u),
    ml_insight_id TEXT NOT NULL,
    document_id TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL CHECK (btrim(title) <> ''),
    summary TEXT NOT NULL CHECK (btrim(summary) <> ''),
    analysis JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(analysis) = 'object'),
    sources JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(sources) = 'array'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS insights_company_published_id_idx
    ON insights (company_id, id DESC);

CREATE TABLE IF NOT EXISTS chat_threads (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id),
    insight_id UUID NOT NULL REFERENCES insights(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, insight_id)
);

CREATE INDEX IF NOT EXISTS chat_threads_insight_id_idx ON chat_threads (insight_id);
