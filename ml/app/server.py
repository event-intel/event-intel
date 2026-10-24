"""
ML Service HTTP Server.
Provides REST API endpoints for news ETL ingestion, hybrid search,
feature-engineered ranking, agentic insight generation, and interactive chat.
Runs via FastAPI & Uvicorn.
"""

import os
import json
import logging
from uuid import UUID
from typing import Dict, Any, Optional, List, Tuple

from fastapi import FastAPI, HTTPException, Body
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse
from pydantic import BaseModel
import uvicorn

logging.basicConfig(level=logging.INFO, format="%(asctime)s [%(levelname)s] %(name)s: %(message)s")
logger = logging.getLogger("ml.server")

# Инициализация пайплайнов
from .etl.pipeline import ETLPipeline
from .pipeline.feed_generator import PersonalizedInsightPipeline
from .database.connection import ConnectionPoolExhausted, connection_lease, load_sql

etl_pipeline = ETLPipeline()
insight_pipeline = PersonalizedInsightPipeline()

class ChatServiceUnavailable(RuntimeError):
    """Raised when chat context cannot be loaded or persisted."""


def generate_insight_chat_reply(
    company_id: str,
    insight_id: str,
    message: str,
    insight: Optional[Dict[str, Any]] = None,
    history: Optional[List[Dict[str, str]]] = None
) -> Dict[str, Any]:
    api_key = os.environ.get("LLM_API_KEY") or os.environ.get("OPENAI_API_KEY")
    if not api_key:
        raise ChatServiceUnavailable(
            "LLM model is unavailable: LLM_API_KEY or OPENAI_API_KEY environment variable is not configured."
        )

    if insight is None:
        insight = {"id": insight_id, "title": "Бизнес-инсайт"}

    try:
        from .ai.gateway import create_chat_completion, normalize_model_name
        try:
            company = insight_pipeline.fetch_company_profile(company_id) or {}
        except Exception as e:
            logger.warning(f"Could not fetch company profile for {company_id}: {e}")
            company = {}
        company_context = insight_pipeline.extractor.format_company_context(company)
        system_prompt = (
            "Ты — экспертный финансовый консультант и аналитик Альфа-Банка.\n"
            "Отвечай на вопросы руководства корпоративного клиента четко, лаконично, "
            "с опорой на финансовый профиль компании и продукты Альфа-Банка.\n\n"
            f"КОНТЕКСТ КОМПАНИИ:\n{company_context}\n\n"
            "ИСХОДНЫЙ ИНСАЙТ:\n"
            f"{json.dumps(insight, ensure_ascii=False, default=str)}"
        )
        messages = [{"role": "system", "content": system_prompt}]
        for item in (history or []):
            if "role" in item and "content" in item:
                messages.append({"role": item["role"], "content": item["content"]})
            elif "question" in item:
                messages.append({"role": "user", "content": item["question"]})
                messages.append({"role": "assistant", "content": item.get("answer", "")})
        messages.append({"role": "user", "content": message})

        model_name = normalize_model_name(os.environ.get("CHAT_LLM_MODEL") or os.environ.get("LLM_MODEL") or "deepseek/deepseek-v4.1-flash")
        response_text = create_chat_completion(
            messages=messages,
            model=model_name,
            temperature=0.2,
            max_tokens=2000
        )
        if not response_text:
            raise RuntimeError("LLM returned an empty chat response.")
    except Exception as e:
        logger.error(f"Chat query failed: {e}")
        raise RuntimeError(f"LLM model '{model_name}' execution failed: {e}") from e

    conversation_messages = []
    for item in (history or []):
        if "role" in item and "content" in item:
            conversation_messages.append({"role": item["role"], "content": item["content"]})
        elif "question" in item:
            conversation_messages.append({"role": "user", "content": item["question"]})
            conversation_messages.append({"role": "assistant", "content": item.get("answer", "")})
    conversation_messages.append({"role": "user", "content": message})
    conversation_messages.append({"role": "assistant", "content": response_text})

    return {
        "role": "assistant",
        "content": response_text,
        "company_id": company_id,
        "insight_id": insight_id,
        "messages": conversation_messages
    }

app = FastAPI(
    title="Alfa-Bank Business Insight ML Engine",
    description="Hybrid Search + Feature Ranking + Multi-step Agentic RAG for Corporate Business Analytics",
    version="1.0.0"
)

app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)


@app.exception_handler(ConnectionPoolExhausted)
def handle_connection_pool_exhaustion(_, exc: ConnectionPoolExhausted):
    return JSONResponse(status_code=503, content={"detail": str(exc)})


class FeedRequest(BaseModel):
    company_id: str
    query: Optional[str] = None
    top_n: Optional[int] = 3
    offset: int = 0

class ChatRequest(BaseModel):
    company_id: str
    insight_id: UUID
    message: str

@app.get("/health")
def health_check():
    return {
        "status": "healthy",
        "service": "ml-engine",
        "model": os.environ.get("LLM_MODEL", "deepseek/deepseek-v4.1-flash"),
        "database_configured": bool(os.environ.get("DATABASE_URL"))
    }

@app.post("/api/ml/etl/sync")
def run_etl_sync():
    """Запуск синхронизации новостей, парсинга журнала аналитики и векторизации."""
    try:
        res = etl_pipeline.run_full_sync()
        return res
    except ConnectionPoolExhausted as e:
        raise HTTPException(status_code=503, detail=str(e)) from e
    except Exception as e:
        logger.error(f"ETL Sync failed: {e}")
        raise HTTPException(status_code=500, detail=str(e))

@app.post("/api/ml/etl/load_analytics")
def load_analytics_endpoint(analytics_dir: str = "data/analytics"):
    """Парсинг документов любого расширения (.html, .pdf, .txt) в единую таблицу documents."""
    try:
        res = etl_pipeline.load_analytics_from_directory(dir_path=analytics_dir)
        return res
    except ConnectionPoolExhausted as e:
        raise HTTPException(status_code=503, detail=str(e)) from e
    except Exception as e:
        logger.error(f"Load analytics failed: {e}")
        raise HTTPException(status_code=500, detail=str(e))

@app.post("/api/ml/etl/parse_documents")
def parse_documents_endpoint(path: str = "data/analytics", source_type: str = "news"):
    """Парсинг документов любого расширения (.html, .pdf, .txt) из файла или каталога."""
    try:
        if os.path.isfile(path):
            doc = etl_pipeline.ingest_file(path, default_source_type=source_type)
            return {"status": "success", "processed": 1 if doc else 0, "document": doc}
        else:
            docs = etl_pipeline.load_from_directory(path, default_source_type=source_type)
            return {"status": "success", "processed": len(docs), "documents": docs}
    except ConnectionPoolExhausted as e:
        raise HTTPException(status_code=503, detail=str(e)) from e
    except Exception as e:
        logger.error(f"Parse documents failed: {e}")
        raise HTTPException(status_code=500, detail=str(e))

@app.post("/api/ml/feed/personalized")
def generate_feed(payload: FeedRequest):
    """Формирование персональной ленты инсайтов через Hybrid Search + Feature Ranking + Agent."""
    try:
        res = insight_pipeline.run_personalized_feed_generation(
            company_id=payload.company_id,
            user_query=payload.query,
            top_n_insights=payload.top_n or 3,
            offset=payload.offset
        )
        return res
    except ConnectionPoolExhausted as e:
        raise HTTPException(status_code=503, detail=str(e)) from e
    except Exception as e:
        logger.error(f"Feed generation failed: {e}")
        raise HTTPException(status_code=500, detail=str(e))

@app.post("/api/ml/chat/query")
def chat_query(payload: ChatRequest):
    """Интерактивный диалог с AI-ассистентом с учетом контекста компании и экспертизы банка."""
    try:
        return generate_insight_chat_reply(
            payload.company_id,
            str(payload.insight_id),
            payload.message
        )
    except LookupError as e:
        raise HTTPException(status_code=404, detail=str(e))
    except ChatServiceUnavailable as e:
        raise HTTPException(status_code=503, detail=str(e))
    except Exception as e:
        logger.error(f"Chat query failed: {e}")
        raise HTTPException(status_code=500, detail=str(e))

@app.get("/api/ml/traces/{trace_id}")
def get_trace(trace_id: str):
    """Получение пошаговых аудиторских логов агентной цепочки."""
    try:
        with connection_lease() as conn:
            if conn is None:
                raise HTTPException(status_code=503, detail="Database is unavailable")
            with conn.cursor() as cur:
                cur.execute(load_sql("get_agent_trace.sql"), (trace_id,))
                row = cur.fetchone()
                if not row:
                    raise HTTPException(status_code=404, detail="Трассировка не найдена")
                cols = [desc[0] for desc in cur.description]
                return dict(zip(cols, row))
    except HTTPException:
        raise
    except ConnectionPoolExhausted as e:
        raise HTTPException(status_code=503, detail=str(e)) from e
    except Exception as e:
        logger.exception("Could not load trace %s", trace_id)
        raise HTTPException(status_code=500, detail=str(e))

def run_standalone_server(port: int = 8000):
    """Запуск серверов ML (gRPC на порту 50052 + HTTP на порту 8000)."""
    grpc_port = int(os.environ.get("GRPC_PORT", "50052"))
    try:
        from .grpc_server import create_grpc_server
        grpc_srv = create_grpc_server(port=grpc_port)
        grpc_srv.start()
        logger.info(f"ML Agent gRPC Server running on 0.0.0.0:{grpc_port}")
    except Exception as e:
        logger.error(f"Failed to start ML Agent gRPC Server on port {grpc_port}: {e}")

    uvicorn.run("app.server:app", host="0.0.0.0", port=port, reload=False)


if __name__ == "__main__":
    port = int(os.environ.get("PORT", 8000))
    run_standalone_server(port)
