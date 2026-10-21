-- Поиск наиболее релевантной экспертизы Альфа-Банка по теме новости в таблице documents
SELECT
    id,
    title AS report_title,
    published_at AS release_date,
    analytics_type AS topic,
    macro_indicators,
    bank_official_stance,
    recommended_banking_products,
    summary AS key_findings
FROM documents
WHERE source_type = 'bank_analytics'
  AND (analytics_type = %s OR category ILIKE '%%' || %s || '%%' OR title ILIKE '%%' || %s || '%%')
ORDER BY published_at DESC
LIMIT 1;
