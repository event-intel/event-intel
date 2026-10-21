-- ====================================================================
-- ML Schema Migration 000001_ml_init.up.sql
-- Database: PostgreSQL 15+ with pgvector
-- Target: Alfa-Bank Hackathon ML Knowledge Base & Vector Store
-- ====================================================================

-- 1. Enable required extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pg_trgm";
CREATE EXTENSION IF NOT EXISTS "vector";

-- 2. Company profiles cache & feature attributes (from df_Uid_data_hack.csv)
CREATE TABLE IF NOT EXISTS company_profiles (
    synthetic_u VARCHAR(64) PRIMARY KEY,
    group_id VARCHAR(64),
    org_type VARCHAR(64),
    okfs_name TEXT,
    company_age_gradation VARCHAR(32),
    eco_mark_label VARCHAR(64),
    main_okved_code VARCHAR(32),
    main_okved_name TEXT,
    revenue_company NUMERIC(20, 2) DEFAULT 0,
    cl_type VARCHAR(32),
    has_rko BOOLEAN DEFAULT false,
    has_guarantee BOOLEAN DEFAULT false,
    has_loan BOOLEAN DEFAULT false,
    has_leasing BOOLEAN DEFAULT false,
    has_deposit BOOLEAN DEFAULT false,
    has_salary_project BOOLEAN DEFAULT false,
    has_factoring BOOLEAN DEFAULT false,
    fts_flag BOOLEAN DEFAULT false,
    fts_country_name TEXT,
    negative_mark BOOLEAN DEFAULT false,
    workers_fns VARCHAR(64),
    workers_spark VARCHAR(64),
    city VARCHAR(128),
    region VARCHAR(128),
    top_counterparty_ids TEXT[] DEFAULT '{}',
    profile_summary TEXT,
    profile_embedding vector(1536),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_company_profiles_okved ON company_profiles(main_okved_code);
CREATE INDEX IF NOT EXISTS idx_company_profiles_group ON company_profiles(group_id);
CREATE INDEX IF NOT EXISTS idx_company_profiles_revenue ON company_profiles(revenue_company);
CREATE INDEX IF NOT EXISTS idx_company_profiles_city_region ON company_profiles(city, region);

-- 3. Company person links (from df_Fid_Uid_link_hack.csv)
CREATE TABLE IF NOT EXISTS company_person_links (
    synthetic_f VARCHAR(64) NOT NULL,
    synthetic_u VARCHAR(64) NOT NULL,
    city_name VARCHAR(128),
    rc_name VARCHAR(128),
    PRIMARY KEY (synthetic_f, synthetic_u)
);

CREATE INDEX IF NOT EXISTS idx_cpl_synthetic_f ON company_person_links(synthetic_f);
CREATE INDEX IF NOT EXISTS idx_cpl_synthetic_u ON company_person_links(synthetic_u);

-- 4. B2B Transaction Network Links (from df_Uid_payment_hack.csv)
CREATE TABLE IF NOT EXISTS b2b_network_links (
    payer_id VARCHAR(64) NOT NULL,
    beneficiary_id VARCHAR(64) NOT NULL,
    pay_amt NUMERIC(20, 2) NOT NULL DEFAULT 0,
    pay_cnt INT NOT NULL DEFAULT 0,
    relation_type VARCHAR(32) DEFAULT 'counterparty',
    normalized_weight FLOAT DEFAULT 0.0,
    PRIMARY KEY (payer_id, beneficiary_id)
);

CREATE INDEX IF NOT EXISTS idx_b2b_payer ON b2b_network_links(payer_id);
CREATE INDEX IF NOT EXISTS idx_b2b_beneficiary ON b2b_network_links(beneficiary_id);
CREATE INDEX IF NOT EXISTS idx_b2b_pay_amt ON b2b_network_links(pay_amt DESC);

-- 5. Raw Documents (external business news, bank analytics, industry reports)
CREATE TABLE IF NOT EXISTS raw_documents (
    document_id TEXT PRIMARY KEY,
    source_type VARCHAR(32) NOT NULL, -- 'news', 'bank_analytics', 'regulatory', 'macro_report'
    source_name VARCHAR(128) NOT NULL,
    title TEXT NOT NULL,
    summary TEXT NOT NULL,
    raw_text TEXT NOT NULL,
    keywords TEXT[] DEFAULT '{}',
    category VARCHAR(100),
    okved_codes TEXT[] DEFAULT '{}',
    entities JSONB DEFAULT '{}'::jsonb, -- {"companies": [], "persons": [], "countries": [], "metrics": {}}
    sentiment VARCHAR(32) DEFAULT 'neutral', -- 'positive', 'negative', 'neutral', 'volatile'
    urgency INT DEFAULT 1, -- 1 (low) to 5 (critical)
    source_url TEXT NOT NULL,
    content_hash VARCHAR(64) UNIQUE,
    published_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    embedding vector(1536),
    tsv_content tsvector GENERATED ALWAYS AS (
        to_tsvector('russian', coalesce(title, '') || ' ' || coalesce(summary, '') || ' ' || coalesce(raw_text, ''))
    ) STORED
);

CREATE INDEX IF NOT EXISTS idx_raw_docs_source_type ON raw_documents(source_type);
CREATE INDEX IF NOT EXISTS idx_raw_docs_published_at ON raw_documents(published_at DESC);
CREATE INDEX IF NOT EXISTS idx_raw_docs_category ON raw_documents(category);
CREATE INDEX IF NOT EXISTS idx_raw_docs_tsv ON raw_documents USING gin(tsv_content);
CREATE INDEX IF NOT EXISTS idx_raw_docs_keywords ON raw_documents USING gin(keywords);
CREATE INDEX IF NOT EXISTS idx_raw_docs_okved_codes ON raw_documents USING gin(okved_codes);
CREATE INDEX IF NOT EXISTS idx_raw_docs_entities ON raw_documents USING gin(entities jsonb_path_ops);

-- 6. Document Chunks (for granular semantic RAG)
CREATE TABLE IF NOT EXISTS document_chunks (
    id BIGSERIAL PRIMARY KEY,
    document_id TEXT NOT NULL REFERENCES raw_documents(document_id) ON DELETE CASCADE,
    chunk_index INT NOT NULL,
    section_title TEXT,
    chunk_text TEXT NOT NULL,
    embedding vector(1536),
    metadata JSONB DEFAULT '{}'::jsonb,
    tsv_chunk tsvector GENERATED ALWAYS AS (
        to_tsvector('russian', coalesce(chunk_text, ''))
    ) STORED
);

CREATE INDEX IF NOT EXISTS idx_chunks_document_id ON document_chunks(document_id);
CREATE INDEX IF NOT EXISTS idx_chunks_tsv ON document_chunks USING gin(tsv_chunk);

-- 7. Bank Analytics Reports (Alfa-Bank Macroeconomic Research Knowledge Base)
-- Note: Redundant massive raw_text was removed in favor of high-density key_findings,
-- structured macro_indicators, and granular document_chunks for token/storage efficiency.
CREATE TABLE IF NOT EXISTS bank_analytics_reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id TEXT REFERENCES raw_documents(document_id) ON DELETE SET NULL,
    report_title TEXT NOT NULL,
    release_date DATE NOT NULL,
    topic VARCHAR(128) NOT NULL, -- 'key_rate', 'inflation', 'commodities', 'bonds', 'labor', 'consumption'
    analytics_type VARCHAR(64) DEFAULT 'MACRO_MONETARY', -- 'MACRO_KEY_RATE', 'FIXED_INCOME_DEBT', 'COMMODITIES_METALS', 'LABOR_CONSUMPTION', 'STRATEGY_TACTICAL'
    macro_indicators JSONB DEFAULT '{}'::jsonb, -- {"key_rate": 14.0, "cpi_yoy": 8.5, "gdp_revised": 0.1}
    sector_outlook JSONB DEFAULT '{}'::jsonb, -- {"46": "neutral", "24": "negative", "01": "positive"}
    key_findings TEXT NOT NULL, -- Concise analytical conclusions and market drivers
    bank_official_stance TEXT NOT NULL, -- Official Alfa-Bank expert outlook and guidance
    recommended_banking_products TEXT[] DEFAULT '{}',
    embedding vector(1536),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_bank_reports_topic ON bank_analytics_reports(topic);
CREATE INDEX IF NOT EXISTS idx_bank_reports_date ON bank_analytics_reports(release_date DESC);

-- 8. Personalized Insights Feed (Output of RAG + Ranking + LLM Agent)
CREATE TABLE IF NOT EXISTS personalized_insights (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id VARCHAR(64) NOT NULL REFERENCES company_profiles(synthetic_u) ON DELETE CASCADE,
    document_id TEXT REFERENCES raw_documents(document_id) ON DELETE SET NULL,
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

-- 9. Agent Execution Traces (Auditability, Multi-step Traceability, Token tracking)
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
    cited_chunk_ids BIGINT[] DEFAULT '{}',
    cited_document_ids TEXT[] DEFAULT '{}',
    tokens_consumed INT DEFAULT 0,
    estimated_cost_rub NUMERIC(8, 4) DEFAULT 0,
    execution_time_ms INT DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_traces_company ON agent_execution_traces(company_id);
CREATE INDEX IF NOT EXISTS idx_traces_insight ON agent_execution_traces(insight_id);
CREATE INDEX IF NOT EXISTS idx_traces_created ON agent_execution_traces(created_at DESC);

-- 10. Vector Similarity Indexes (HNSW for high-speed sub-millisecond retrieval)
DO $$
BEGIN
    -- Check if pgvector supports HNSW
    IF EXISTS (
        SELECT 1 FROM pg_am WHERE amname = 'hnsw'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_raw_docs_embedding_hnsw ON raw_documents USING hnsw (embedding vector_cosine_ops) WITH (m = 16, ef_construction = 64);';
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_chunks_embedding_hnsw ON document_chunks USING hnsw (embedding vector_cosine_ops) WITH (m = 16, ef_construction = 64);';
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_bank_reports_embedding_hnsw ON bank_analytics_reports USING hnsw (embedding vector_cosine_ops) WITH (m = 16, ef_construction = 64);';
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_company_profiles_embedding_hnsw ON company_profiles USING hnsw (profile_embedding vector_cosine_ops) WITH (m = 16, ef_construction = 64);';
    ELSE
        -- Fallback to ivfflat if hnsw is not built
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_raw_docs_embedding_ivfflat ON raw_documents USING ivfflat (embedding vector_cosine_ops) WITH (lists = 100);';
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_chunks_embedding_ivfflat ON document_chunks USING ivfflat (embedding vector_cosine_ops) WITH (lists = 100);';
    END IF;
END $$;
