-- Многоканальный гибридный поиск с Reciprocal Rank Fusion (RRF) по единой таблице documents
WITH
-- 1. Канал векторного поиска (Dense HNSW Cosine Similarity)
vector_candidates AS (
    SELECT
        d.id,
        1 - (d.embedding <=> %s::vector) AS vector_similarity,
        ROW_NUMBER() OVER (ORDER BY d.embedding <=> %s::vector ASC) AS rank_vec
    FROM documents d
    WHERE d.embedding IS NOT NULL
    LIMIT 50
),
-- 2. Канал сферы деятельности (ОКВЭД и отрасль)
okved_candidates AS (
    SELECT
        d.id,
        CASE
            WHEN %s = ANY(d.okved_codes) THEN 1.0
            WHEN EXISTS (SELECT 1 FROM unnest(d.okved_codes) code WHERE code LIKE %s || '%%') THEN 0.75
            ELSE 0.3
        END AS okved_score,
        ROW_NUMBER() OVER (
            ORDER BY (
                CASE
                    WHEN %s = ANY(d.okved_codes) THEN 1.0
                    WHEN EXISTS (SELECT 1 FROM unnest(d.okved_codes) code WHERE code LIKE %s || '%%') THEN 0.75
                    ELSE 0.3
                END
            ) DESC, d.published_at DESC
        ) AS rank_okved
    FROM documents d
    WHERE %s = ANY(d.okved_codes)
       OR EXISTS (SELECT 1 FROM unnest(d.okved_codes) code WHERE code LIKE %s || '%%')
       OR d.category ILIKE '%%Макроэкономика%%'
    LIMIT 50
),
-- 3. Канал графа связанных контрагентов и группы компаний
graph_candidates AS (
    SELECT
        d.id,
        CASE
            WHEN d.entities->'companies' ?| %s::text[] THEN 1.0
            WHEN EXISTS (
                SELECT 1 FROM companies rel
                WHERE rel.synthetic_u = ANY(%s::text[])
                  AND (
                      rel.main_okved_code = ANY(d.okved_codes)
                      OR EXISTS (SELECT 1 FROM unnest(d.okved_codes) code WHERE rel.main_okved_code LIKE code || '%%' OR code LIKE split_part(rel.main_okved_code, '.', 1) || '%%')
                  )
            ) THEN 0.85
            WHEN EXISTS (
                SELECT 1 FROM companies g_comp
                WHERE g_comp.group_id = %s AND g_comp.group_id <> '' AND g_comp.group_id <> '__none__'
                  AND (
                      g_comp.main_okved_code = ANY(d.okved_codes)
                      OR EXISTS (SELECT 1 FROM unnest(d.okved_codes) code WHERE g_comp.main_okved_code LIKE code || '%%' OR code LIKE split_part(g_comp.main_okved_code, '.', 1) || '%%')
                  )
            ) THEN 0.80
            ELSE 0.5
        END AS graph_score,
        ROW_NUMBER() OVER (ORDER BY d.published_at DESC) AS rank_graph
    FROM documents d
    WHERE
        d.entities->'companies' ?| %s::text[]
        OR EXISTS (
            SELECT 1 FROM companies rel
            WHERE rel.synthetic_u = ANY(%s::text[])
              AND (
                  rel.main_okved_code = ANY(d.okved_codes)
                  OR EXISTS (SELECT 1 FROM unnest(d.okved_codes) code WHERE rel.main_okved_code LIKE code || '%%' OR code LIKE split_part(rel.main_okved_code, '.', 1) || '%%')
              )
        )
        OR EXISTS (
            SELECT 1 FROM companies g_comp
            WHERE g_comp.group_id = %s AND g_comp.group_id <> '' AND g_comp.group_id <> '__none__'
              AND (
                  g_comp.main_okved_code = ANY(d.okved_codes)
                  OR EXISTS (SELECT 1 FROM unnest(d.okved_codes) code WHERE g_comp.main_okved_code LIKE code || '%%' OR code LIKE split_part(g_comp.main_okved_code, '.', 1) || '%%')
              )
        )
    LIMIT 50
),
-- 4. Канал полнотекстового поиска (BM25 / tsvector)
fts_candidates AS (
    SELECT
        d.id,
        ts_rank_cd(d.tsv_content, plainto_tsquery('russian', %s)) AS fts_score,
        ROW_NUMBER() OVER (ORDER BY ts_rank_cd(d.tsv_content, plainto_tsquery('russian', %s)) DESC) AS rank_fts
    FROM documents d
    WHERE d.tsv_content @@ plainto_tsquery('russian', %s)
    LIMIT 50
),
-- 5. Объединение по формуле Reciprocal Rank Fusion (RRF)
all_doc_ids AS (
    SELECT id FROM vector_candidates
    UNION
    SELECT id FROM okved_candidates
    UNION
    SELECT id FROM graph_candidates
    UNION
    SELECT id FROM fts_candidates
)
SELECT
    d.id,
    d.id AS document_id,
    d.source_type,
    d.source_name,
    d.file_type,
    d.title,
    d.summary,
    d.category,
    d.analytics_type,
    d.okved_codes,
    d.entities,
    d.macro_indicators,
    d.bank_official_stance,
    d.recommended_banking_products,
    d.sentiment,
    d.urgency,
    d.source_url,
    d.published_at,
    COALESCE(vc.vector_similarity, 0.0) AS vector_similarity,
    COALESCE(oc.okved_score, 0.0) AS okved_score,
    COALESCE(gc.graph_score, 0.0) AS graph_score,
    COALESCE(fc.fts_score, 0.0) AS fts_score,
    -- RRF Score: k = 60
    (
        COALESCE(1.0 / (60.0 + vc.rank_vec), 0.0) * 1.5 +
        COALESCE(1.0 / (60.0 + oc.rank_okved), 0.0) * 1.2 +
        COALESCE(1.0 / (60.0 + gc.rank_graph), 0.0) * 2.0 +
        COALESCE(1.0 / (60.0 + fc.rank_fts), 0.0) * 1.0
    ) AS rrf_score
FROM all_doc_ids a
JOIN documents d ON d.id = a.id
LEFT JOIN vector_candidates vc ON vc.id = a.id
LEFT JOIN okved_candidates oc ON oc.id = a.id
LEFT JOIN graph_candidates gc ON gc.id = a.id
LEFT JOIN fts_candidates fc ON fc.id = a.id
ORDER BY rrf_score DESC, d.id ASC
LIMIT %s;
