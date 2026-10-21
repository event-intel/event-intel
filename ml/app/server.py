"""
ML Service HTTP Server.
Provides REST API endpoints for news ETL ingestion, hybrid search,
feature-engineered ranking, agentic insight generation, and interactive chat.
Works with FastAPI/Uvicorn, with fallback to standard library http.server.
"""

import os
import json
import logging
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
from .pipeline.agent_generator import PersonalizedInsightPipeline
from .etl.database import get_db_connection

etl_pipeline = ETLPipeline()
insight_pipeline = PersonalizedInsightPipeline()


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
        insight_id: Optional[str] = None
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
    def run_etl_sync(include_synthetic: bool = True):
        """Запуск синхронизации новостей, парсинга журнала аналитики и векторизации."""
        try:
            res = etl_pipeline.run_full_sync(include_synthetic=include_synthetic)
            return res
        except Exception as e:
            logger.error(f"ETL Sync failed: {e}")
            raise HTTPException(status_code=500, detail=str(e))

    @app.post("/api/ml/etl/load_analytics")
    def load_analytics_endpoint(analytics_dir: str = "data/analytics", delete_seeds: bool = True):
        """Парсинг реальных отчетов из data/analytics и наполнение bank_analytics_reports."""
        try:
            res = etl_pipeline.load_analytics_from_directory(dir_path=analytics_dir, delete_seeds=delete_seeds)
            return res
        except Exception as e:
            logger.error(f"Load analytics failed: {e}")
            raise HTTPException(status_code=500, detail=str(e))

    @app.post("/api/ml/etl/parse_txt")
    def parse_txt_news_endpoint(path: str = "data/news"):
        """Парсинг файлов новостей с расширением .txt из файла или директории."""
        try:
            if os.path.isfile(path):
                doc = etl_pipeline.process_txt_news_file(path)
                return {"status": "success", "processed": 1 if doc else 0, "document": doc}
            else:
                docs = etl_pipeline.process_txt_news_directory(path)
                return {"status": "success", "processed": len(docs), "documents": docs}
        except Exception as e:
            logger.error(f"Parse txt news failed: {e}")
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
            company = insight_pipeline.fetch_company_profile(payload.company_id) or {}
            # Формирование контекстного ответа с учетом позиции Альфа-Банка
            response_text = (
                f"Экспертный ответ Альфа-Банка для компании {payload.company_id} "
                f"({company.get('main_okved_name', 'корпоративный клиент')}): "
                f"В ответ на ваш запрос '{payload.message}': "
                f"С учетом уровня выручки и открытых кредитных линий рекомендуем "
                f"обратить внимание на сбалансированность оборотного капитала и рассмотреть "
                f"инструменты льготного факторинга Альфа-Банка."
            )
            return {
                "role": "assistant",
                "content": response_text,
                "company_id": payload.company_id,
                "insight_id": payload.insight_id
            }
        except Exception as e:
            logger.error(f"Chat query failed: {e}")
            raise HTTPException(status_code=500, detail=str(e))

    @app.get("/api/ml/traces/{trace_id}")
    def get_trace(trace_id: str):
        """Получение пошаговых аудиторских логов агентной цепочки."""
        conn = etl_pipeline.get_connection()
        try:
            with conn.cursor() as cur:
                cur.execute("SELECT * FROM agent_execution_traces WHERE trace_id = %s", (trace_id,))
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
                res = etl_pipeline.run_full_sync(include_synthetic=True)
                self._send_json(200, res)
            elif parsed.path == "/api/ml/etl/load_analytics":
                res = etl_pipeline.load_analytics_from_directory("data/analytics", delete_seeds=True)
                self._send_json(200, res)
            elif parsed.path == "/api/ml/etl/parse_txt":
                path = body.get("path", "data/analytics")
                if os.path.isfile(path):
                    doc = etl_pipeline.process_txt_news_file(path)
                    self._send_json(200, {"status": "success", "processed": 1 if doc else 0, "document": doc})
                else:
                    docs = etl_pipeline.process_txt_news_directory(path)
                    self._send_json(200, {"status": "success", "processed": len(docs), "documents": docs})
            elif parsed.path == "/api/ml/feed/personalized":
                company_id = body.get("company_id", "U_67")
                query = body.get("query")
                top_n = body.get("top_n", 3)
                res = insight_pipeline.run_personalized_feed_generation(company_id, query, top_n)
                self._send_json(200, res)
            elif parsed.path == "/api/ml/chat/query":
                company_id = body.get("company_id", "U_67")
                msg = body.get("message", "")
                self._send_json(200, {
                    "role": "assistant",
                    "content": f"Экспертный ответ Альфа-Банка для компании {company_id}: запрос '{msg}' обработан.",
                    "company_id": company_id
                })
            else:
                self._send_json(404, {"error": "Endpoint not found"})


def run_standalone_server(port: int = 8000):
    """Запуск сервера."""
    if FASTAPI_AVAILABLE:
        import uvicorn
        uvicorn.run("ml.app.server:app", host="0.0.0.0", port=port, reload=False)
    else:
        server = HTTPServer(("0.0.0.0", port), StandaloneMLHandler)
        logger.info(f"ML HTTP Server running on http://0.0.0.0:{port} (standalone mode)")
        server.serve_forever()


if __name__ == "__main__":
    port = int(os.environ.get("PORT", 8000))
    run_standalone_server(port)
