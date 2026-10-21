-- ====================================================================
-- ML Schema Migration 000002_seed_bank_analytics.up.sql
-- Removes deprecated static seed news.
-- Real reports are parsed dynamically from data/analytics via ETL pipeline.
-- ====================================================================

DELETE FROM bank_analytics_reports 
WHERE id::text LIKE 'a0000001-%';
