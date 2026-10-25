-- ====================================================================
-- Core Backend Migration 000002_companies.up.sql
-- Storage of Corporate Client Profiles, Holdings, and B2B Transactions
-- ====================================================================

CREATE TABLE IF NOT EXISTS companies (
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
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
    );

CREATE INDEX IF NOT EXISTS idx_companies_okved ON companies(main_okved_code);
CREATE INDEX IF NOT EXISTS idx_companies_group ON companies(group_id);
CREATE INDEX IF NOT EXISTS idx_companies_revenue ON companies(revenue_company);
CREATE INDEX IF NOT EXISTS idx_companies_city_region ON companies(city, region);

CREATE TABLE IF NOT EXISTS company_person_links (
                                                    synthetic_f VARCHAR(64) NOT NULL,
    synthetic_u VARCHAR(64) NOT NULL REFERENCES companies(synthetic_u) ON DELETE CASCADE,
    city_name VARCHAR(128),
    rc_name VARCHAR(128),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (synthetic_f, synthetic_u)
    );

CREATE INDEX IF NOT EXISTS idx_cpl_synthetic_f ON company_person_links(synthetic_f);
CREATE INDEX IF NOT EXISTS idx_cpl_synthetic_u ON company_person_links(synthetic_u);

CREATE TABLE IF NOT EXISTS b2b_transactions (
                                                payer_id VARCHAR(64) NOT NULL REFERENCES companies(synthetic_u) ON DELETE CASCADE,
    beneficiary_id VARCHAR(64) NOT NULL REFERENCES companies(synthetic_u) ON DELETE CASCADE,
    pay_amt NUMERIC(20, 2) NOT NULL DEFAULT 0,
    pay_cnt INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (payer_id, beneficiary_id)
    );

CREATE INDEX IF NOT EXISTS idx_b2b_payer ON b2b_transactions(payer_id);
CREATE INDEX IF NOT EXISTS idx_b2b_beneficiary ON b2b_transactions(beneficiary_id);
CREATE INDEX IF NOT EXISTS idx_b2b_amt ON b2b_transactions(pay_amt DESC);

CREATE TABLE IF NOT EXISTS company_memberships (
                                                   user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    company_id VARCHAR(64) NOT NULL REFERENCES companies(synthetic_u) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, company_id)
    );

CREATE INDEX IF NOT EXISTS company_memberships_company_id_idx ON company_memberships (company_id);