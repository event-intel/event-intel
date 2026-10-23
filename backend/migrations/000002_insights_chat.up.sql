CREATE TABLE companies (
    synthetic_u VARCHAR(64) PRIMARY KEY,
    group_id VARCHAR(64),
    org_type VARCHAR(64),
    okfs_name TEXT,
    company_age_gradation VARCHAR(32),
    eco_mark_label VARCHAR(64),
    main_okved_code VARCHAR(32),
    main_okved_name TEXT,
    revenue_company NUMERIC(20, 2) NOT NULL DEFAULT 0,
    cl_type VARCHAR(32),
    has_rko BOOLEAN NOT NULL DEFAULT false,
    has_guarantee BOOLEAN NOT NULL DEFAULT false,
    has_loan BOOLEAN NOT NULL DEFAULT false,
    has_leasing BOOLEAN NOT NULL DEFAULT false,
    has_deposit BOOLEAN NOT NULL DEFAULT false,
    has_salary_project BOOLEAN NOT NULL DEFAULT false,
    has_factoring BOOLEAN NOT NULL DEFAULT false,
    fts_flag BOOLEAN NOT NULL DEFAULT false,
    fts_country_name TEXT,
    negative_mark BOOLEAN NOT NULL DEFAULT false,
    workers_fns VARCHAR(64),
    workers_spark VARCHAR(64),
    city VARCHAR(128),
    region VARCHAR(128),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX companies_okved_idx ON companies (main_okved_code);
CREATE INDEX companies_group_idx ON companies (group_id);
CREATE INDEX companies_revenue_idx ON companies (revenue_company DESC);
CREATE INDEX companies_city_region_idx ON companies (city, region);

CREATE TABLE company_memberships (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    company_id VARCHAR(64) NOT NULL REFERENCES companies(synthetic_u) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, company_id)
);

CREATE INDEX company_memberships_company_id_idx ON company_memberships (company_id);

CREATE TABLE company_person_links (
    synthetic_f VARCHAR(64) NOT NULL,
    synthetic_u VARCHAR(64) NOT NULL REFERENCES companies(synthetic_u) ON DELETE CASCADE,
    city_name VARCHAR(128),
    rc_name VARCHAR(128),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (synthetic_f, synthetic_u)
);

CREATE INDEX company_person_links_person_idx ON company_person_links (synthetic_f);
CREATE INDEX company_person_links_company_idx ON company_person_links (synthetic_u);

CREATE TABLE b2b_transactions (
    payer_id VARCHAR(64) NOT NULL REFERENCES companies(synthetic_u) ON DELETE CASCADE,
    beneficiary_id VARCHAR(64) NOT NULL REFERENCES companies(synthetic_u) ON DELETE CASCADE,
    pay_amt NUMERIC(20, 2) NOT NULL DEFAULT 0,
    pay_cnt INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (payer_id, beneficiary_id)
);

CREATE INDEX b2b_transactions_payer_idx ON b2b_transactions (payer_id);
CREATE INDEX b2b_transactions_beneficiary_idx ON b2b_transactions (beneficiary_id);
CREATE INDEX b2b_transactions_amount_idx ON b2b_transactions (pay_amt DESC);

CREATE TABLE insights (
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

CREATE INDEX insights_company_published_id_idx
    ON insights (company_id, id DESC);

CREATE TABLE chat_threads (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id),
    insight_id UUID NOT NULL REFERENCES insights(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, insight_id)
);

CREATE INDEX chat_threads_insight_id_idx ON chat_threads (insight_id);
