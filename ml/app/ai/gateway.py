"""
LLM Gateway Client Manager for Alfa-Bank Hackathon.
Handles API key resolution, primary and backup base URLs,
model name normalization, and resilient chat completion execution.
"""

import os
import logging
import threading
from typing import Dict, Any, List, Optional, Iterator
from openai import OpenAI, APIConnectionError

logger = logging.getLogger("ai.gateway")

# Кеш OpenAI-клиентов по base_url. Без кеша каждый вызов LLM (инсайт, чат)
# поднимал новое TCP+TLS-соединение — +0.1..0.5с к latency каждого вызова.
# Клиенты потокобезопасны, поэтому кеш защищаем только на запись.
_client_cache: Dict[str, OpenAI] = {}
_client_cache_lock = threading.Lock()

DEFAULT_PRIMARY_BASE_URL = "https://changellenge.up.railway.app/v1"
DEFAULT_FALLBACK_BASE_URL = "https://api.alfahack-gateway26.ru/v1"
DEFAULT_MODEL = "deepseek/deepseek-v4.1-flash"

MODEL_MAP = {
    "qwen3.6-35b-a3b": "qwen/qwen3.6-35b-a3b",
    "qwen3.6": "qwen/qwen3.6-35b-a3b",
    "deepseek-v4.1-flash": "deepseek/deepseek-v4.1-flash",
    "deepseek": "deepseek/deepseek-v4.1-flash",
    "glm-5.3-flash": "z-ai/glm-5.3-flash",
    "glm": "z-ai/glm-5.3-flash",
    "gemma-4-26b-a4b-it": "google/gemma-4-26b-a4b-it",
    "gemma": "google/gemma-4-26b-a4b-it",
    "qwen3-vl-30b-a3b-instruct": "qwen/qwen3-vl-30b-a3b-instruct",
    "kimi-k2.6": "moonshotai/kimi-k2.6",
    "kimi": "moonshotai/kimi-k2.6"
}


def normalize_model_name(name: Optional[str]) -> str:
    if not name:
        return DEFAULT_MODEL
    clean = name.strip()
    if "/" in clean:
        return clean
    return MODEL_MAP.get(clean.lower(), clean)


def get_api_key() -> Optional[str]:
    return (
        os.environ.get("LLM_API_KEY")
        or os.environ.get("OPENAI_API_KEY")
    )


def estimate_tokens(text: str) -> int:
    """Грубая оценка токенов без вызова API (~3 символа на токен для RU/EN смеси).
    Раньше в трейсы писались захардкоженные 650/850 токенов — фикция в аудите."""
    if not text:
        return 0
    return max(1, len(text) // 3)

def get_base_urls() -> List[str]:
    configured = os.environ.get("LLM_BASE_URL", DEFAULT_PRIMARY_BASE_URL)
    configured_fallback = os.environ.get("LLM_FALLBACK_BASE_URL")
    urls = []
    if configured and configured.strip():
        urls.append(configured.strip().rstrip("/"))
    if configured_fallback and configured_fallback.strip():
        fb = configured_fallback.strip().rstrip("/")
        if fb not in urls and "alfahack-gateway26.ru" not in fb:
            urls.append(fb)
    if not urls:
        urls.append(DEFAULT_PRIMARY_BASE_URL)
    return urls


def _client_for(base_url: str, api_key: str) -> OpenAI:
    """Возвращает закешированный клиент для гейтвея (переиспользование соединений)."""
    with _client_cache_lock:
        client = _client_cache.get(base_url)
        if client is None:
            client = OpenAI(api_key=api_key, base_url=base_url)
            _client_cache[base_url] = client
        return client


def create_chat_completion(
    messages: List[Dict[str, Any]],
    model: Optional[str] = None,
    temperature: float = 0.2,
    response_format: Optional[Dict[str, str]] = None,
    max_tokens: Optional[int] = 8192,
    timeout: Optional[float] = None
) -> str:
    """
    Executes chat completion with automatic fallback across configured gateway URLs.
    """
    api_key = get_api_key()
    if not api_key:
        raise RuntimeError("LLM_API_KEY is not configured.")

    try:
        req_timeout = float(timeout) if timeout is not None else float(os.environ.get("LLM_HTTP_TIMEOUT", "180"))
    except (ValueError, TypeError):
        req_timeout = 180.0

    model_name = normalize_model_name(model or os.environ.get("LLM_MODEL", DEFAULT_MODEL))
    base_urls = get_base_urls()

    last_error = None
    for base_url in base_urls:
        try:
            client = _client_for(base_url, api_key)
            kwargs: Dict[str, Any] = {
                "model": model_name,
                "messages": messages,
                "temperature": temperature,
            }
            if response_format:
                kwargs["response_format"] = response_format
            if max_tokens:
                kwargs["max_tokens"] = max_tokens
            # Per-request timeout перекрывает дефолт клиента (клиенты кешируются).
            kwargs["timeout"] = req_timeout

            response = client.chat.completions.create(**kwargs)
            choice = response.choices[0]
            content = choice.message.content
            if content and content.strip():
                return content.strip()

            reasoning = getattr(choice.message, "reasoning_content", None)
            if reasoning and reasoning.strip():
                logger.info("Using reasoning_content as fallback content for %s", model_name)
                return reasoning.strip()

            return (content or "").strip()
        except APIConnectionError as e:
            logger.warning("Connection failed to gateway %s: %s. Trying fallback...", base_url, e)
            last_error = e
        except Exception as e:
            logger.error("Error from gateway %s for model %s: %s", base_url, model_name, e)
            last_error = e
            continue

    raise RuntimeError(f"All LLM gateways failed. Last error: {last_error}") from last_error


def create_chat_completion_stream(
    messages: List[Dict[str, Any]],
    model: Optional[str] = None,
    temperature: float = 0.2,
    max_tokens: Optional[int] = None,
    timeout: Optional[float] = None
) -> Iterator[str]:
    """
    Потоковая генерация (SSE у гейтвея): отдаёт дельты текста по мере прихода.

    Политика failover: пока не пришла ни одна дельта — можно молча переключиться
    на следующий гейтвей. Если обрыв случился посреди ответа, повторный запрос
    исказил бы уже показанный пользователю текст — завершаем стрим как есть.
    """
    api_key = get_api_key()
    if not api_key:
        raise RuntimeError("LLM_API_KEY is not configured.")

    try:
        req_timeout = float(timeout) if timeout is not None else float(os.environ.get("LLM_HTTP_TIMEOUT", "180"))
    except (ValueError, TypeError):
        req_timeout = 180.0

    model_name = normalize_model_name(model or os.environ.get("LLM_MODEL", DEFAULT_MODEL))
    base_urls = get_base_urls()

    last_error: Optional[Exception] = None
    for base_url in base_urls:
        produced = False
        try:
            client = _client_for(base_url, api_key)
            kwargs: Dict[str, Any] = {
                "model": model_name,
                "messages": messages,
                "temperature": temperature,
                "stream": True,
                "timeout": req_timeout,
            }
            if max_tokens:
                kwargs["max_tokens"] = max_tokens

            stream = client.chat.completions.create(**kwargs)
            for chunk in stream:
                choices = getattr(chunk, "choices", None)
                if not choices:
                    continue
                delta = choices[0].delta
                text = getattr(delta, "content", None)
                if text:
                    produced = True
                    yield text
            if produced:
                return
            # Пустой стрим от гейтвея — пробуем следующий.
            last_error = RuntimeError(f"gateway {base_url} returned an empty stream")
            logger.warning("Empty stream from gateway %s, trying fallback...", base_url)
        except Exception as e:
            if produced:
                # Обрыв после начала выдачи: не ретраим, чтобы не задвоить текст.
                logger.warning("Stream from gateway %s interrupted after partial output: %s", base_url, e)
                return
            last_error = e
            logger.warning("Streaming failed to gateway %s: %s. Trying fallback...", base_url, e)
            continue

    raise RuntimeError(f"All LLM gateways failed (stream). Last error: {last_error}") from last_error