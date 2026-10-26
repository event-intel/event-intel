"""
ML Service HTTP Server.
Provides REST API endpoints for news ETL ingestion, hybrid search,
feature-engineered ranking, agentic insight generation, and interactive chat.
Runs via FastAPI & Uvicorn.
"""

import os
import json
import time
import logging
import threading
from uuid import UUID
from typing import Dict, Any, Optional, List, Tuple

from fastapi import FastAPI, HTTPException, Body
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import StreamingResponse
from pydantic import BaseModel
import uvicorn
from dotenv import load_dotenv

load_dotenv()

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


# Профиль компании запрашивается у Go-бэкенда по gRPC на КАЖДОЕ сообщение чата.
# Кеш на 5 минут убирает этот roundtrip из горячего пути — профили демо-компаний
# почти не меняются, а страница чата шлёт сообщения подряд.
_company_profile_cache: Dict[str, Tuple[Dict[str, Any], float]] = {}
_company_profile_lock = threading.Lock()
_COMPANY_PROFILE_TTL_SECONDS = 300.0


def _cached_company_profile(company_id: str) -> Dict[str, Any]:
    now = time.time()
    with _company_profile_lock:
        hit = _company_profile_cache.get(company_id)
        if hit and now - hit[1] < _COMPANY_PROFILE_TTL_SECONDS:
            return hit[0]
    try:
        company = insight_pipeline.fetch_company_profile(company_id) or {}
    except Exception as e:
        logger.warning(f"Could not fetch company profile for {company_id}: {e}")
        company = {}
    if company:
        with _company_profile_lock:
            _company_profile_cache[company_id] = (company, now)
    return company


def chat_max_tokens() -> int:
    """Потолок длины ответа чата.
    Для reasoning-моделей (Qwen-35B) reasoning_tokens (~2500) вычитаются
    из общего бюджета токенов шлюза, поэтому потолок должен быть не менее 8192,
    иначе ответ обрезается на полуслове."""
    try:
        value = int(os.environ.get("CHAT_MAX_TOKENS", "") or 8192)
    except ValueError:
        return 8192
    return value if value >= 1000 else 8192


def _clean_chat_response(text: str) -> str:
    import re
    if not text:
        return ""
    cleaned = text.strip()

    # 1. Strip XML-style thinking tags (including unclosed tags when token limit cuts it off)
    cleaned = re.sub(r"(?is)<think>.*?(?:</think>|$)", "", cleaned).strip()
    cleaned = re.sub(r"(?is)<thought>.*?(?:</thought>|$)", "", cleaned).strip()

    # 2. If text starts with an explicit drafting block or English thoughts
    # e.g. "*Wait,...*", "(Self-Correction...)", "Check constraints:", etc.,
    # find the first line containing Russian text or a markdown header
    if re.match(r"^\s*(?:\*Wait|[(\[]?(?:Self-Correction|Check constraints|Thinking process|Verification|Draft)|Structure:)", cleaned, re.IGNORECASE):
        match = re.search(r"\n(?=(?:#{1,4}\s+|[\*\-]\s+|[0-9]+\.\s+|[А-ЯЁ]))(?=[^\n]*[А-ЯЁа-яё])", cleaned)
        if match:
            candidate = cleaned[match.start():].strip()
            if len(candidate) > 50:
                cleaned = candidate

    # 3. Strip standalone preamble markers at the very top of the text (only from the start!)
    cleaned = re.sub(r"^\s*\(Done\.?\)\s*\n?", "", cleaned, flags=re.IGNORECASE).strip()
    cleaned = re.sub(r"^\s*\[Output matches.*?\][^\n]*\n?", "", cleaned, flags=re.IGNORECASE).strip()
    cleaned = re.sub(r"^\s*Output generation\.?\s*\n?", "", cleaned, flags=re.IGNORECASE).strip()
    cleaned = re.sub(r"^\s*I will generate it now\.?\s*\n?", "", cleaned, flags=re.IGNORECASE).strip()
    cleaned = re.sub(r"^\s*Proceeds\.?\s*\n?", "", cleaned, flags=re.IGNORECASE).strip()
    cleaned = re.sub(r"^\s*(?:Ответ|Финальный ответ):\s*\n?", "", cleaned, flags=re.IGNORECASE).strip()

    return cleaned or text.strip()


def _build_chat_messages(
    company_id: str,
    insight_id: str,
    message: str,
    insight: Optional[Dict[str, Any]],
    history: Optional[List[Dict[str, str]]]
) -> List[Dict[str, str]]:
    """Единый конструктор промпта чата для unary- и stream-путей."""
    if insight is None:
        insight = {"id": insight_id, "title": "Бизнес-инсайт"}
    company = _cached_company_profile(company_id)
    company_context = insight_pipeline.extractor.format_company_context(company)
    # Компактный контекст инсайта: полный JSON (до десятков КБ) замедлял
    # генерацию и вылетал за контекстное окно. Оставляем только значимые поля.
    def _clip(value: Any, limit: int = 1200) -> str:
        text = str(value or "").strip()
        return text[:limit] + ("…" if len(text) > limit else "")
    insight_context = "\n".join([
        f"Заголовок: {_clip(insight.get('title'), 200)}",
        f"Факты события: {_clip(insight.get('event_facts'))}",
        f"Почему важно: {_clip(insight.get('relevance_reason'), 600)}",
        f"Риски: {_clip(insight.get('potential_risks'), 600)}",
        f"Возможности: {_clip(insight.get('potential_opportunities'), 600)}",
        f"Позиция Альфа-Банка: {_clip(insight.get('alfa_bank_position'), 600)}",
    ])
    system_prompt = (
        "Ты — ведущий финансовый консультант и корпоративный аналитик Альфа-Банка.\n"
        "Отвечай строго на русском языке в профессиональном тоне, используя структурированный Markdown "
        "(заголовки, списки, сравнительные таблицы решений).\n"
        "Твой ответ сразу читает руководство компании: сформулируй ясный, практичный и готовый ответ "
        "с конкретными банковскими продуктами Альфа-Банка. "
        "Категорически запрещено выводить черновики, промежуточные рассуждения, мета-комментарии или английский текст самопроверки.\n\n"
        f"КОНТЕКСТ КОМПАНИИ:\n{company_context}\n\n"
        "ИСХОДНЫЙ ИНСАЙТ:\n"
        f"{insight_context}"
    )
    messages = [{"role": "system", "content": system_prompt}]
    # Defense in depth: бэкенд уже ограничивает историю 8 сообщениями,
    # здесь дублируем ограничение на случай других вызовов.
    trimmed_history = list(history or [])[-8:]
    for item in trimmed_history:
        if "role" in item and "content" in item:
            messages.append({"role": item["role"], "content": item["content"]})
        elif "question" in item:
            messages.append({"role": "user", "content": item["question"]})
            messages.append({"role": "assistant", "content": item.get("answer", "")})
    messages.append({"role": "user", "content": message})
    return messages


def _conversation_messages(
    history: Optional[List[Dict[str, str]]], message: str, answer: str
) -> List[Dict[str, str]]:
    conversation_messages = []
    for item in list(history or [])[-8:]:
        if "role" in item and "content" in item:
            conversation_messages.append({"role": item["role"], "content": item["content"]})
        elif "question" in item:
            conversation_messages.append({"role": "user", "content": item["question"]})
            conversation_messages.append({"role": "assistant", "content": item.get("answer", "")})
    conversation_messages.append({"role": "user", "content": message})
    conversation_messages.append({"role": "assistant", "content": answer})
    return conversation_messages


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

    model_name = os.environ.get("CHAT_LLM_MODEL") or os.environ.get("LLM_MODEL") or "deepseek/deepseek-v4.1-flash"
    try:
        from .ai.gateway import create_chat_completion, normalize_model_name
        messages = _build_chat_messages(company_id, insight_id, message, insight, history)
        trimmed_history = list(history or [])[-8:]

        model_name = normalize_model_name(model_name)
        chat_timeout = float(os.environ.get("CHAT_LLM_TIMEOUT", "120"))
        response_text = create_chat_completion(
            messages=messages,
            model=model_name,
            temperature=0.2,
            max_tokens=chat_max_tokens(),
            timeout=chat_timeout
        )
        if not response_text:
            raise RuntimeError("LLM returned an empty chat response.")
        response_text = _clean_chat_response(response_text)
    except Exception as e:
        logger.error(f"Chat query failed: {e}")
        raise ChatServiceUnavailable(f"LLM model '{model_name}' execution failed: {e}") from e

    conversation_messages = _conversation_messages(trimmed_history, message, response_text)

    return {
        "role": "assistant",
        "content": response_text,
        "company_id": company_id,
        "insight_id": insight_id,
        "messages": conversation_messages
    }


def generate_insight_chat_reply_stream(
    company_id: str,
    insight_id: str,
    message: str,
    insight: Optional[Dict[str, Any]] = None,
    history: Optional[List[Dict[str, str]]] = None
):
    """Потоковый вариант чата: отдаёт дельты текста по мере генерации.
    Первый токен приходит через ~1-3с вместо 10-60с мёртвого ожидания.
    Промпт идентичен unary-пути (_build_chat_messages)."""
    api_key = os.environ.get("LLM_API_KEY") or os.environ.get("OPENAI_API_KEY")
    if not api_key:
        raise ChatServiceUnavailable(
            "LLM model is unavailable: LLM_API_KEY or OPENAI_API_KEY environment variable is not configured."
        )
    model_name = os.environ.get("CHAT_LLM_MODEL") or os.environ.get("LLM_MODEL") or "deepseek/deepseek-v4.1-flash"
    try:
        from .ai.gateway import create_chat_completion_stream, normalize_model_name
        messages = _build_chat_messages(company_id, insight_id, message, insight, history)
        model_name = normalize_model_name(model_name)
        chat_timeout = float(os.environ.get("CHAT_LLM_TIMEOUT", "120"))
        yield from create_chat_completion_stream(
            messages=messages,
            model=model_name,
            temperature=0.2,
            max_tokens=chat_max_tokens(),
            timeout=chat_timeout
        )
    except ChatServiceUnavailable:
        raise
    except Exception as e:
        logger.error(f"Chat stream failed: {e}")
        raise ChatServiceUnavailable(f"LLM model '{model_name}' execution failed: {e}") from e

def _cors_origins() -> List[str]:
    raw = os.environ.get("CORS_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000")
    return [origin.strip() for origin in raw.split(",") if origin.strip()]

app = FastAPI(
    title="Alfa-Bank Business Insight ML Engine",
    description="Hybrid Search + Feature Ranking + Multi-step Agentic RAG for Corporate Business Analytics",
    version="1.0.0"
)

# allow_origins=["*"] вместе с allow_credentials=True — невалидная комбинация
# по спецификации CORS: браузеры отбрасывают такие ответы.
app.add_middleware(
    CORSMiddleware,
    allow_origins=_cors_origins(),
    allow_credentials=True,
    allow_methods=["GET", "POST", "OPTIONS"],
    allow_headers=["Authorization", "Content-Type"],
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


class ChatStreamRequest(BaseModel):
    """Тело запроса потокового чата. insight_id — строка (uuid) для совместимости
    с Go-клиентом, insight/history опциональны как в unary-пути."""
    company_id: str
    insight_id: str
    message: str
    insight: Optional[Dict[str, Any]] = None
    history: Optional[List[Dict[str, str]]] = None


def _sse(event: str, payload: Dict[str, Any]) -> str:
    return f"event: {event}\ndata: {json.dumps(payload, ensure_ascii=False)}\n\n"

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

@app.post("/api/ml/chat/stream")
def chat_stream(payload: ChatStreamRequest):
    """Потоковый чат (SSE). События:
    - delta: {"text": "..."}      — очередная дельта ответа
    - done:  {"content": "полный ответ", "company_id", "insight_id"}
    - error: {"message": "...", "partial": bool}
    Синхронный генератор: FastAPI исполняет его в threadpool, блокирующий
    OpenAI-SDK стримит дельты без задержек."""
    def event_source():
        accumulated: List[str] = []
        try:
            for delta in generate_insight_chat_reply_stream(
                payload.company_id,
                payload.insight_id,
                payload.message,
                insight=payload.insight,
                history=payload.history,
            ):
                accumulated.append(delta)
                yield _sse("delta", {"text": delta})
        except ChatServiceUnavailable as e:
            partial = bool(accumulated)
            logger.error(f"Chat stream failed (partial={partial}): {e}")
            yield _sse("error", {"message": str(e), "partial": partial})
            return
        except Exception as e:
            logger.error(f"Chat stream failed: {e}")
            yield _sse("error", {"message": "LLM chat streaming failed", "partial": bool(accumulated)})
            return
        content = "".join(accumulated).strip()
        if not content:
            yield _sse("error", {"message": "LLM returned an empty chat response", "partial": False})
            return
        yield _sse("done", {
            "role": "assistant",
            "content": content,
            "company_id": payload.company_id,
            "insight_id": payload.insight_id,
        })

    return StreamingResponse(
        event_source(),
        media_type="text/event-stream",
        headers={
            "Cache-Control": "no-cache",
            "Connection": "keep-alive",
            # Прокси не должны буферизовать SSE-поток.
            "X-Accel-Buffering": "no",
        },
    )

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