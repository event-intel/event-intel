"""
LLM Gateway Client Manager for Alfa-Bank Hackathon.
Handles API key resolution, primary and backup base URLs,
model name normalization, and resilient chat completion execution.
"""

import os
import logging
from typing import Dict, Any, List, Optional
from openai import OpenAI, APIConnectionError

logger = logging.getLogger("ai.gateway")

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
        or "sk-YJkUhu8medmTENALbK1DXg"
    )


def get_base_urls() -> List[str]:
    configured = os.environ.get("LLM_BASE_URL")
    configured_fallback = os.environ.get("LLM_FALLBACK_BASE_URL")
    urls = []
    if configured:
        urls.append(configured.rstrip("/"))
    if configured_fallback and configured_fallback.rstrip("/") not in urls:
        urls.append(configured_fallback.rstrip("/"))
    for u in [DEFAULT_PRIMARY_BASE_URL, DEFAULT_FALLBACK_BASE_URL]:
        if u not in urls:
            urls.append(u)
    return urls


def create_chat_completion(
    messages: List[Dict[str, Any]],
    model: Optional[str] = None,
    temperature: float = 0.2,
    response_format: Optional[Dict[str, str]] = None,
    max_tokens: Optional[int] = 8192,
    timeout: float = 90.0
) -> str:
    """
    Executes chat completion with automatic fallback across configured gateway URLs.
    """
    api_key = get_api_key()
    if not api_key:
        raise RuntimeError("LLM_API_KEY is not configured.")

    model_name = normalize_model_name(model or os.environ.get("LLM_MODEL", DEFAULT_MODEL))
    base_urls = get_base_urls()

    last_error = None
    for base_url in base_urls:
        try:
            client = OpenAI(api_key=api_key, base_url=base_url, timeout=timeout)
            kwargs: Dict[str, Any] = {
                "model": model_name,
                "messages": messages,
                "temperature": temperature,
            }
            if response_format:
                kwargs["response_format"] = response_format
            if max_tokens:
                kwargs["max_tokens"] = max_tokens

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
