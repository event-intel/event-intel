"""
Multi-source Multi-format Document Ingestion Module.
Supports any file extension (.html, .pdf, .txt), RSS feeds, and local analytical materials.
Prepares documents for unified LLM normalization and storage in the 'documents' table.
"""

import os
import logging
import urllib.request
import xml.etree.ElementTree as ET
from email.utils import parsedate_to_datetime
from datetime import datetime, timezone
from typing import List, Dict, Any, Optional

from .cleaner import clean_text, extract_file_content, compute_content_hash

logger = logging.getLogger("etl.fetcher")


def _normalize_rss_published_at(value: str) -> str:
    """Return a timezone-aware ISO timestamp, falling back to ingestion time."""
    if not value or not value.strip():
        return datetime.now(timezone.utc).isoformat()

    try:
        try:
            published_at = parsedate_to_datetime(value)
        except (TypeError, ValueError):
            published_at = datetime.fromisoformat(value.replace("Z", "+00:00"))

        if published_at.tzinfo is None:
            published_at = published_at.replace(tzinfo=timezone.utc)
        return published_at.astimezone(timezone.utc).isoformat()
    except (TypeError, ValueError, OverflowError):
        logger.warning("Invalid RSS publication date %r; using ingestion time", value)
        return datetime.now(timezone.utc).isoformat()


class DocumentFetcher:
    """Универсальный сборщик документов любого формата (.html, .pdf, .txt, RSS)."""

    DEFAULT_FEEDS = [
        {"name": "ЦБ РФ Пресс-релизы", "url": "https://www.cbr.ru/rss/eventrss/", "category": "Макроэкономика"},
        {"name": "Интерфакс Экономика", "url": "https://www.interfax.ru/rss.asp", "category": "Бизнес"},
        {"name": "РБК Экономика", "url": "https://rssexport.rbc.ru/rbcnews/news/30/full.rss", "category": "Экономика"}
    ]

    SUPPORTED_EXTENSIONS = {".txt", ".html", ".htm", ".pdf"}

    def __init__(self, feeds: Optional[List[Dict[str, str]]] = None):
        self.feeds = feeds or self.DEFAULT_FEEDS

    def fetch_from_file(self, file_path: str, default_source_type: str = "news") -> Optional[Dict[str, Any]]:
        """
        Универсальный парсер одного файла любого поддерживаемого формата (.html, .pdf, .txt).
        Извлекает текст, заголовок, хеш и метаданные.
        """
        if not os.path.exists(file_path):
            return None

        ext = os.path.splitext(file_path)[1].lower()
        if ext not in self.SUPPORTED_EXTENSIONS:
            return None

        try:
            extracted = extract_file_content(file_path)
            raw_text = extracted["raw_text"]
            if not raw_text or len(raw_text) < 15:
                return None

            filename = extracted["filename"]
            source_type = default_source_type
            if any(term in filename.lower() for term in ["alfa", "policy_rate", "бонд", "inflation", "gold", "steel"]):
                source_type = "bank_analytics"

            source_name = "Центр макроэкономического анализа Альфа-Банка" if source_type == "bank_analytics" else "Деловые новости"
            doc_id = f"doc_{extracted['content_hash'][:16]}"

            return {
                "document_id": doc_id,
                "title": extracted["title"],
                "raw_text": raw_text,
                "file_type": extracted["file_type"],
                "source_type": source_type,
                "source_name": source_name,
                "source_url": f"file://{os.path.abspath(file_path)}",
                "content_hash": extracted["content_hash"],
                "published_at": datetime.now(timezone.utc).isoformat()
            }
        except Exception as e:
            logger.error(f"Ошибка чтения файла {file_path}: {e}")
            return None

    def fetch_from_directory(self, dir_path: str, default_source_type: str = "news") -> List[Dict[str, Any]]:
        """
        Рекурсивно сканирует директорию на наличие файлов .html, .pdf, .txt
        и возвращает список документов для обработки в ETL.
        """
        documents = []
        if not os.path.exists(dir_path):
            logger.warning(f"Директория {dir_path} не найдена.")
            return []

        for root, _, files in os.walk(dir_path):
            for file in sorted(files):
                if file.startswith("."):
                    continue
                ext = os.path.splitext(file)[1].lower()
                if ext in self.SUPPORTED_EXTENSIONS:
                    file_path = os.path.join(root, file)
                    doc = self.fetch_from_file(file_path, default_source_type=default_source_type)
                    if doc:
                        documents.append(doc)

        logger.info(f"Загружено {len(documents)} документов из {dir_path}")
        return documents

    def fetch_from_rss(self, feed_url: str, source_name: str, category: str = "Бизнес") -> List[Dict[str, Any]]:
        """Загружает и парсит RSS-ленту."""
        documents = []
        try:
            req = urllib.request.Request(
                feed_url,
                headers={"User-Agent": "AlfaHackathonEventIntelBot/1.0 (+http://alfabank.ru)"}
            )
            with urllib.request.urlopen(req, timeout=8) as response:
                content = response.read()

            root = ET.fromstring(content)
            channel = root.find("channel")
            items = channel.findall("item") if channel is not None else root.findall(".//item")

            for item in items[:15]:
                title = item.findtext("title", "").strip()
                link = item.findtext("link", "").strip()
                description = item.findtext("description", "").strip()
                pub_date = item.findtext("pubDate", "")

                full_text = clean_text(description)
                if not title or len(full_text) < 20:
                    continue

                c_hash = compute_content_hash(title, full_text)
                documents.append({
                    "document_id": f"rss_{c_hash[:16]}",
                    "source_type": "news",
                    "source_name": source_name,
                    "title": title,
                    "raw_text": full_text,
                    "file_type": "html",
                    "source_url": link or feed_url,
                    "content_hash": c_hash,
                    "category": category,
                    "published_at": _normalize_rss_published_at(pub_date)
                })
        except Exception as e:
            logger.warning(f"Ошибка при загрузке RSS ленты {source_name} ({feed_url}): {e}")

        return documents

    def fetch_all_configured_rss(self) -> List[Dict[str, Any]]:
        """Опрашивает все сконфигурированные RSS-каналы."""
        all_docs = []
        for feed in self.feeds:
            docs = self.fetch_from_rss(feed["url"], feed["name"], feed.get("category", "Бизнес"))
            all_docs.extend(docs)
        return all_docs
