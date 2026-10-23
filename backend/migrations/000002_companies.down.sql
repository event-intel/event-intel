-- ====================================================================
-- Core Backend Migration 000002_companies.down.sql
-- ====================================================================

DROP TABLE IF EXISTS b2b_transactions CASCADE;
DROP TABLE IF EXISTS company_person_links CASCADE;
DROP TABLE IF EXISTS companies CASCADE;
DROP TABLE IF EXISTS company_memberships;
