SELECT id
FROM documents
WHERE content_hash = %s
LIMIT 1;
