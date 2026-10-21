-- ====================================================================
-- ML Schema Migration 000001_ml_init.down.sql
-- ====================================================================

DROP TABLE IF EXISTS agent_execution_traces CASCADE;
DROP TABLE IF EXISTS personalized_insights CASCADE;
DROP TABLE IF EXISTS documents CASCADE;
