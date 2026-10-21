from database import insert_document_to_db
from llm_service import extract_document_metadata, generate_embedding


def process_and_store_pipeline(conn, title: str, raw_text: str, source_url: str, source_type: str):
    """Оркестратор: обрабатывает документ через LLM и сохраняет в БД."""

    metadata = extract_document_metadata(title, raw_text)
    summary = metadata.get("summary")
    keywords = metadata.get("keywords", [])
    category = metadata.get("category")

    text_for_embedding = f"Заголовок: {title}. Резюме: {summary}. Теги: {', '.join(keywords)}"
    vector = generate_embedding(text_for_embedding)

    doc_id = insert_document_to_db(
        conn=conn,
        source_type=source_type,
        title=title,
        summary=summary,
        keywords=keywords,
        category=category,
        source_url=source_url,
        vector=vector
    )

    print(f"[{source_type.upper()}] Успешно обработано и сохранено под ID {doc_id}: {title}")