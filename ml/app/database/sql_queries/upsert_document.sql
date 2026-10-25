-- Вставка или обновление документа в единой таблице documents
INSERT INTO documents (
    id, source_type, source_name, source_url, file_type,
    title, summary, category, analytics_type, okved_codes,
    entities, macro_indicators, bank_official_stance,
    recommended_banking_products, sentiment, urgency,
    keywords, content_hash, embedding, published_at
)
VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s)
ON CONFLICT (id) DO UPDATE SET
    title = EXCLUDED.title,
    summary = EXCLUDED.summary,
    category = EXCLUDED.category,
    analytics_type = EXCLUDED.analytics_type,
    okved_codes = EXCLUDED.okved_codes,
    entities = EXCLUDED.entities,
    macro_indicators = EXCLUDED.macro_indicators,
    bank_official_stance = EXCLUDED.bank_official_stance,
    recommended_banking_products = EXCLUDED.recommended_banking_products,
    sentiment = EXCLUDED.sentiment,
    urgency = EXCLUDED.urgency,
    keywords = EXCLUDED.keywords,
    published_at = EXCLUDED.published_at,
    embedding = COALESCE(EXCLUDED.embedding, documents.embedding)
RETURNING id;
