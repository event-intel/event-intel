-- ====================================================================
-- ML Schema Migration 000001_ml_init.down.sql
-- ====================================================================

DROP TABLE IF EXISTS agent_execution_traces CASCADE;
DROP TABLE IF EXISTS personalized_insights CASCADE;
DROP TABLE IF EXISTS bank_analytics_reports CASCADE;
DROP TABLE IF EXISTS document_chunks CASCADE;
DROP TABLE IF EXISTS raw_documents CASCADE;
DROP TABLE IF EXISTS b2b_network_links CASCADE;
DROP TABLE IF EXISTS company_person_links CASCADE;
DROP TABLE IF EXISTS company_profiles CASCADE;
