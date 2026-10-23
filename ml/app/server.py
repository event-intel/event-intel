"""
ML Service HTTP Server.
Provides REST API endpoints for news ETL ingestion, hybrid search,
feature-engineered ranking, agentic insight generation, and interactive chat.
Works with FastAPI/Uvicorn, with fallback to standard library http.server.
"""

import os
import json
import logging
from uuid import UUID
from typing import Dict, Any, Optional

logging.basicConfig(level=logging.INFO, format="%(asctime)s [%(levelname)s] %(name)s: %(message)s")
logger = logging.getLogger("ml.server")

# Попытка импортировать FastAPI
try:
    from fastapi import FastAPI, HTTPException, Body
    from fastapi.middleware.cors import CORSMiddleware
    from pydantic import BaseModel
    FASTAPI_AVAILABLE = True
except ImportError:
    FASTAPI_AVAILABLE = False


# Инициализация пайплайнов
from .etl.pipeline import ETLPipeline
from .pipeline.feed_generator import PersonalizedInsightPipeline
from .database.connection import get_db_connection, load_sql

etl_pipeline = ETLPipeline()
insight_pipeline = PersonalizedInsightPipeline()

class ChatServiceUnavailable(RuntimeError):
    """Raised when chat context cannot be loaded or persisted."""


def generate_insight_chat_reply(company_id: str, insight_id: str, message: str) -> Dict[str, Any]:
    api_key = os.environ.get("LLM_API_KEY") or os.environ.get("OPENAI_API_KEY")
    if not api_key:
        raise ChatServiceUnavailable(
            "LLM model is unavailable: LLM_API_KEY or OPENAI_API_KEY environment variable is not configured."
        )

    try:
        insight, previous_exchanges = insight_pipeline.fetch_insight_chat_context(
            company_id,
            insight_id
        )
    except LookupError:
        raise
    except RuntimeError as e:
        raise ChatServiceUnavailable(str(e)) from e

    model_name = os.environ.get("LLM_MODEL", "Qwen3.6-35B-A3B")
    try:
        from openai import OpenAI
        client = OpenAI(api_key=api_key, base_url=os.environ.get("LLM_BASE_URL"))
        company = insight_pipeline.fetch_company_profile(company_id) or {}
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
        for exchange in previous_exchanges:
            messages.append({"role": "user", "content": exchange["question"]})
            messages.append({"role": "assistant", "content": exchange["answer"]})
        messages.append({"role": "user", "content": message})

        response = client.chat.completions.create(
            model=model_name,
            messages=messages,
            temperature=0.2
        )
        response_text = response.choices[0].message.content
        if not response_text:
            raise RuntimeError("LLM returned an empty chat response.")
    except Exception as e:
        logger.error(f"Chat query failed: {e}")
        raise RuntimeError(f"LLM model '{model_name}' execution failed: {e}") from e

    try:
        insight_pipeline.save_insight_chat_exchange(insight_id, message, response_text)
    except RuntimeError as e:
        raise ChatServiceUnavailable(str(e)) from e

    conversation_messages = []
    for exchange in previous_exchanges:
        conversation_messages.append({"role": "user", "content": exchange["question"]})
        conversation_messages.append({"role": "assistant", "content": exchange["answer"]})
    conversation_messages.append({"role": "user", "content": message})
    conversation_messages.append({"role": "assistant", "content": response_text})

    return {
        "role": "assistant",
        "content": response_text,
        "company_id": company_id,
        "insight_id": insight_id,
        "messages": conversation_messages
    }

if FASTAPI_AVAILABLE:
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

    class FeedRequest(BaseModel):
        company_id: str
        query: Optional[str] = None
        top_n: Optional[int] = 3

    class ChatRequest(BaseModel):
        company_id: str
        insight_id: UUID
        message: str

    @app.get("/health")
    def health_check():
        return {
            "status": "healthy",
            "service": "ml-engine",
            "model": os.environ.get("LLM_MODEL", "Qwen3.6-35B-A3B"),
            "database_configured": bool(os.environ.get("DATABASE_URL"))
        }

    @app.post("/api/ml/etl/sync")
    def run_etl_sync():
        """Запуск синхронизации новостей, парсинга журнала аналитики и векторизации."""
        try:
            res = etl_pipeline.run_full_sync()
            return res
        except Exception as e:
            logger.error(f"ETL Sync failed: {e}")
            raise HTTPException(status_code=500, detail=str(e))

    @app.post("/api/ml/etl/load_analytics")
    def load_analytics_endpoint(analytics_dir: str = "data/analytics"):
        """Парсинг документов любого расширения (.html, .pdf, .txt) в единую таблицу documents."""
        try:
            res = etl_pipeline.load_analytics_from_directory(dir_path=analytics_dir)
            return res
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
                top_n_insights=payload.top_n or 3
            )
            return res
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
        conn = etl_pipeline.get_connection()
        try:
            with conn.cursor() as cur:
                cur.execute(load_sql("get_agent_trace.sql"), (trace_id,))
                row = cur.fetchone()
                if not row:
                    raise HTTPException(status_code=404, detail="Трассировка не найдена")
                cols = [desc[0] for desc in cur.description]
                return dict(zip(cols, row))
        except Exception as e:
            raise HTTPException(status_code=500, detail=str(e))

else:
    # Резервный легковесный HTTP сервер на базе стандартной библиотеки Python
    from http.server import HTTPServer, BaseHTTPRequestHandler
    from urllib.parse import urlparse

    class StandaloneMLHandler(BaseHTTPRequestHandler):
        def _send_json(self, status: int, data: Dict[str, Any]):
            self.send_response(status)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            self.send_header("Access-Control-Allow-Origin", "*")
            self.send_header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
            self.send_header("Access-Control-Allow-Headers", "Content-Type")
            self.end_headers()
            self.wfile.write(json.dumps(data, ensure_ascii=False, indent=2).encode("utf-8"))

        def do_OPTIONS(self):
            self.send_response(200)
            self.send_header("Access-Control-Allow-Origin", "*")
            self.send_header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
            self.send_header("Access-Control-Allow-Headers", "Content-Type")
            self.end_headers()

        def do_GET(self):
            parsed = urlparse(self.path)
            if parsed.path in ("/health", "/api/ml/health"):
                self._send_json(200, {
                    "status": "healthy",
                    "mode": "standalone_http",
                    "model": os.environ.get("LLM_MODEL", "Qwen3.6-35B-A3B")
                })
            else:
                self._send_json(404, {"error": "Not found"})

        def do_POST(self):
            parsed = urlparse(self.path)
            length = int(self.headers.get("Content-Length", 0))
            body_bytes = self.rfile.read(length) if length > 0 else b"{}"
            try:
                body = json.loads(body_bytes.decode("utf-8"))
            except Exception:
                body = {}

            if parsed.path == "/api/ml/etl/sync":
                res = etl_pipeline.run_full_sync()
                self._send_json(200, res)
            elif parsed.path == "/api/ml/etl/load_analytics":
                res = etl_pipeline.load_analytics_from_directory("data/analytics")
                self._send_json(200, res)
            elif parsed.path in ("/api/ml/etl/parse_documents", "/api/ml/etl/parse_txt"):
                path = body.get("path", "data/analytics")
                stype = body.get("source_type", "news")
                if os.path.isfile(path):
                    doc = etl_pipeline.ingest_file(path, default_source_type=stype)
                    self._send_json(200, {"status": "success", "processed": 1 if doc else 0, "document": doc})
                else:
                    docs = etl_pipeline.load_from_directory(path, default_source_type=stype)
                    self._send_json(200, {"status": "success", "processed": len(docs), "documents": docs})
            elif parsed.path == "/api/ml/feed/personalized":
                company_id = body.get("company_id", "U_67")
                query = body.get("query")
                top_n = body.get("top_n", 3)
                res = insight_pipeline.run_personalized_feed_generation(company_id, query, top_n)
                self._send_json(200, res)
            elif parsed.path == "/api/ml/chat/query":
                company_id = body.get("company_id", "U_67")
                insight_id = body.get("insight_id")
                msg = body.get("message", "")
                if not insight_id or not msg:
                    self._send_json(400, {"error": "insight_id and message are required."})
                    return
                try:
                    insight_id = str(UUID(str(insight_id)))
                except ValueError:
                    self._send_json(400, {"error": "insight_id must be a valid UUID."})
                    return

                try:
                    result = generate_insight_chat_reply(company_id, insight_id, msg)
                    self._send_json(200, result)
                except LookupError as e:
                    self._send_json(404, {"error": str(e)})
                except ChatServiceUnavailable as e:
                    self._send_json(503, {"error": str(e)})
                except Exception as e:
                    logger.error(f"Chat query failed: {e}")
                    self._send_json(500, {"error": str(e)})
            else:
                self._send_json(404, {"error": "Endpoint not found"})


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

    if FASTAPI_AVAILABLE:
        import uvicorn
        uvicorn.run("app.server:app", host="0.0.0.0", port=port, reload=False)
    else:
        server = HTTPServer(("0.0.0.0", port), StandaloneMLHandler)
        logger.info(f"ML HTTP Server running on http://0.0.0.0:{port} (standalone mode)")
        server.serve_forever()


if __name__ == "__main__":
    port = int(os.environ.get("PORT", 8000))
    run_standalone_server(port)
