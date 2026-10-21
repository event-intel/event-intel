import psycopg2
from pgvector.psycopg2 import register_vector

def get_db_connection(dsn: str):
    """Создает и возвращает подключение к PostgreSQL с поддержкой pgvector."""
    conn = psycopg2.connect(dsn)
    register_vector(conn)
    return conn

def insert_document_to_db(
    conn,
    source_type: str,
    title: str,
    summary: str,
    keywords: list,
    category: str,
    source_url: str,
    vector: list
) -> int:
    """Сохраняет документ и его векторное представление в БД."""
    with conn.cursor() as cur:
        insert_query = """
        INSERT INTO documents_metadata 
        (source_type, title, summary, keywords, category, source_url, embedding)
        VALUES (%s, %s, %s, %s, %s, %s, %s)
        RETURNING id;
        """
        cur.execute(insert_query, (
            source_type, title, summary, keywords, category, source_url, vector
        ))
        doc_id = cur.fetchone()[0]
        conn.commit()
        return doc_id