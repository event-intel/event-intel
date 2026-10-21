-- ====================================================================
-- ML Schema Migration 000001_ml_init.up.sql
-- Database: PostgreSQL 15+ with pgvector
-- Target: Alfa-Bank Hackathon Unified Knowledge Base & Vector Store
--
-- Architectural Note:
-- 1. Decoupled Company Domain:
--    Master company profiles, person links, and B2B transaction graphs
--    are stored and maintained in the Go Backend (backend/migrations/000002_companies.up.sql)
--    and queried on-demand by ML via gRPC (:50051). They are NOT duplicated here.
-- 2. Unified Documents Architecture:
--    All incoming documents regardless of format (.txt, .pdf, .html)
--    and origin (news, bank analytical research, regulatory releases)
--    are parsed via LLM into a single concise structured table "documents".
-- ====================================================================

-- 1. Enable required extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pg_trgm";
CREATE EXTENSION IF NOT EXISTS "vector";

-- 2. Unified Documents Table
CREATE TABLE IF NOT EXISTS documents (
    id VARCHAR(64) PRIMARY KEY,
    source_type VARCHAR(32) NOT NULL DEFAULT 'news', -- 'news', 'bank_analytics', 'regulatory', 'research'
    source_name VARCHAR(128) NOT NULL,
    source_url TEXT NOT NULL DEFAULT '',
    file_type VARCHAR(16) NOT NULL DEFAULT 'txt', -- 'txt', 'pdf', 'html'
    title TEXT NOT NULL,
    summary TEXT NOT NULL, -- Concise analytical essence / key findings (2-3 paragraphs)
    category VARCHAR(64) NOT NULL DEFAULT 'Макроэкономика',
    analytics_type VARCHAR(64) DEFAULT 'MACRO_KEY_RATE', -- 'MACRO_KEY_RATE', 'MACRO_INFLATION', 'FIXED_INCOME_DEBT', 'COMMODITIES_METALS', 'LABOR_CONSUMPTION', 'GDP_MACRO_STAT', 'STRATEGY_TACTICAL'
    okved_codes TEXT[] DEFAULT '{}',
    entities JSONB DEFAULT '{}'::jsonb, -- {"companies": [], "countries": [], "currencies": []}
    macro_indicators JSONB DEFAULT '{}'::jsonb, -- {"key_rate": 14.0, "inflation": 8.35, "unemployment_rate": 2.3}
    bank_official_stance TEXT, -- Official Alfa-Bank expert outlook and guidance
    recommended_banking_products TEXT[] DEFAULT '{}', -- ['FACTORING', 'INTEREST_RATE_HEDGE', 'ZPP_SALARY_PROJECT']
    sentiment VARCHAR(32) DEFAULT 'neutral', -- 'positive', 'negative', 'neutral', 'volatile'
    urgency INT DEFAULT 2, -- 1 (low) to 5 (critical)
    keywords TEXT[] DEFAULT '{}',
    content_hash VARCHAR(64) UNIQUE,
    published_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    embedding vector(1536),
    tsv_content tsvector GENERATED ALWAYS AS (
        to_tsvector('russian', coalesce(title, '') || ' ' || coalesce(summary, '') || ' ' || coalesce(bank_official_stance, ''))
    ) STORED
);

CREATE INDEX IF NOT EXISTS idx_docs_source_type ON documents(source_type);
CREATE INDEX IF NOT EXISTS idx_docs_analytics_type ON documents(analytics_type);
CREATE INDEX IF NOT EXISTS idx_docs_category ON documents(category);
CREATE INDEX IF NOT EXISTS idx_docs_published_at ON documents(published_at DESC);
CREATE INDEX IF NOT EXISTS idx_docs_tsv ON documents USING gin(tsv_content);
CREATE INDEX IF NOT EXISTS idx_docs_keywords ON documents USING gin(keywords);
CREATE INDEX IF NOT EXISTS idx_docs_okved_codes ON documents USING gin(okved_codes);
CREATE INDEX IF NOT EXISTS idx_docs_entities ON documents USING gin(entities jsonb_path_ops);
CREATE INDEX IF NOT EXISTS idx_docs_macro_indicators ON documents USING gin(macro_indicators jsonb_path_ops);

-- 3. Personalized Insights Feed (Output of RAG + Ranking + LLM Agent)
CREATE TABLE IF NOT EXISTS personalized_insights (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id VARCHAR(64) NOT NULL, -- Logical reference to company master record in Go Backend
    document_id VARCHAR(64) REFERENCES documents(id) ON DELETE SET NULL,
    title TEXT NOT NULL,
    event_facts TEXT NOT NULL,
    relevance_reason TEXT NOT NULL,
    potential_risks TEXT NOT NULL,
    potential_opportunities TEXT NOT NULL,
    alfa_bank_position TEXT NOT NULL,
    recommended_actions JSONB NOT NULL DEFAULT '[]'::jsonb,
    bank_product_offers JSONB NOT NULL DEFAULT '[]'::jsonb,
    sources_grounding JSONB NOT NULL DEFAULT '[]'::jsonb,
    relevance_score FLOAT NOT NULL DEFAULT 0.0,
    ranking_features JSONB NOT NULL DEFAULT '{}'::jsonb,
    model_used VARCHAR(64) NOT NULL,
    agent_trace_id UUID,
    is_verified BOOLEAN DEFAULT true,
    user_feedback VARCHAR(32), -- 'useful', 'hidden', 'inaccurate'
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_insights_company ON personalized_insights(company_id);
CREATE INDEX IF NOT EXISTS idx_insights_created ON personalized_insights(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_insights_score ON personalized_insights(relevance_score DESC);

-- 4. Agent Execution Traces (Auditability, Multi-step Traceability, Token tracking)
CREATE TABLE IF NOT EXISTS agent_execution_traces (
    trace_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    insight_id UUID,
    company_id VARCHAR(64) NOT NULL,
    user_query TEXT,
    step_number INT NOT NULL,
    agent_role VARCHAR(64) NOT NULL, -- 'planner', 'retriever', 'counterparty_analyzer', 'bank_aligner', 'verifier'
    model_name VARCHAR(64) NOT NULL,
    input_state JSONB NOT NULL DEFAULT '{}'::jsonb,
    output_state JSONB NOT NULL DEFAULT '{}'::jsonb,
    cited_document_ids TEXT[] DEFAULT '{}',
    tokens_consumed INT DEFAULT 0,
    estimated_cost_rub NUMERIC(8, 4) DEFAULT 0,
    execution_time_ms INT DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_traces_company ON agent_execution_traces(company_id);
CREATE INDEX IF NOT EXISTS idx_traces_insight ON agent_execution_traces(insight_id);
CREATE INDEX IF NOT EXISTS idx_traces_created ON agent_execution_traces(created_at DESC);

-- 5. Vector Similarity Index (HNSW on unified documents table)
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_am WHERE amname = 'hnsw'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_documents_embedding_hnsw ON documents USING hnsw (embedding vector_cosine_ops) WITH (m = 16, ef_construction = 64);';
    ELSE
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_documents_embedding_ivfflat ON documents USING ivfflat (embedding vector_cosine_ops) WITH (lists = 100);';
    END IF;
END $$;
