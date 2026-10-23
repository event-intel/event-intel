-- Загрузка последних аналитических отчетов Альфа-Банка для ранжирования
SELECT id, title AS report_title, analytics_type AS topic,
macro_indicators, bank_official_stance, recommended_banking_products
FROM documents
WHERE source_type = 'bank_analytics'
ORDER BY published_at DESC
LIMIT 10;
