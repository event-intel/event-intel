"""
Text Preprocessing, Multi-format Document Extraction (.html, .pdf, .txt),
Normalization, and Deduplication for the Unified ETL Pipeline.
"""

import os
import re
import hashlib
import logging
from typing import List, Dict, Any, Tuple
from html.parser import HTMLParser

logger = logging.getLogger("etl.cleaner")


class HTMLStripper(HTMLParser):
    """Извлекает чистый текст и заголовок из HTML документов без внешних зависимостей."""

    def __init__(self):
        super().__init__()
        self.reset()
        self.fed: List[str] = []
        self.title: str = ""
        self.in_title: bool = False
        self.skip: bool = False

    def handle_starttag(self, tag, attrs):
        if tag in ("script", "style", "nav", "footer", "noscript", "svg"):
            self.skip = True
        elif tag == "title":
            self.in_title = True
        elif tag in ("p", "div", "br", "li", "h1", "h2", "h3", "h4", "tr"):
            self.fed.append("\n")

    def handle_endtag(self, tag):
        if tag in ("script", "style", "nav", "footer", "noscript", "svg"):
            self.skip = False
        elif tag == "title":
            self.in_title = False
        elif tag in ("p", "div", "li", "h1", "h2", "h3"):
            self.fed.append("\n")

    def handle_data(self, d):
        if self.in_title:
            self.title += d
        elif not self.skip:
            self.fed.append(d)

    def get_result(self) -> Tuple[str, str]:
        raw_text = "".join(self.fed)
        return self.title.strip(), raw_text


def extract_file_content(file_path: str) -> Dict[str, Any]:
    """
    Универсальное извлечение текста и заголовка из файлов любого формата (.html, .pdf, .txt).
    """
    if not os.path.exists(file_path):
        raise FileNotFoundError(f"Файл {file_path} не существует.")

    filename = os.path.basename(file_path)
    ext = os.path.splitext(filename)[1].lower().lstrip(".")
    if not ext:
        ext = "txt"

    title = ""
    raw_text = ""

    # 1. Парсинг HTML
    if ext in ("html", "htm"):
        try:
            with open(file_path, "r", encoding="utf-8", errors="ignore") as f:
                html_data = f.read()
            stripper = HTMLStripper()
            stripper.feed(html_data)
            extracted_title, raw_text = stripper.get_result()
            title = extracted_title
        except Exception as e:
            logger.error(f"Ошибка парсинга HTML файла {file_path}: {e}")

    # 2. Парсинг PDF
    elif ext == "pdf":
        try:
            import pypdf
            reader = pypdf.PdfReader(file_path)
            pages_text = []
            for page in reader.pages:
                t = page.extract_text()
                if t:
                    pages_text.append(t)
            raw_text = "\n\n".join(pages_text)
            if reader.metadata and reader.metadata.title:
                title = reader.metadata.title
        except ImportError:
            # Резервное извлечение текстовых блоков из байтового потока
            try:
                with open(file_path, "rb") as f:
                    content = f.read().decode("latin1", errors="ignore")
                matches = re.findall(r"\(([^\(\)]{4,})\)\s*T[jJ]", content)
                raw_text = " ".join(matches)
            except Exception as e:
                logger.error(f"Ошибка резервного чтения PDF {file_path}: {e}")
        except Exception as e:
            logger.error(f"Ошибка чтения PDF файла {file_path}: {e}")

    # 3. Парсинг TXT
    else:
        ext = "txt"
        try:
            with open(file_path, "r", encoding="utf-8", errors="ignore") as f:
                raw_text = f.read()
        except Exception as e:
            logger.error(f"Ошибка чтения текстового файла {file_path}: {e}")

    # Извлечение заголовка по смысловой строке
    if not title and raw_text:
        lines = [line.strip() for line in raw_text.splitlines() if line.strip()]
        for line in lines[:10]:
            l_clean = line.lstrip("#").lstrip("=").strip()
            if re.match(r"^\d{1,2}\s+[а-яА-Яa-zA-Z]+\s+\d{4}", l_clean):
                continue
            if l_clean.lower() in ("центр макроэкономического анализа", "альфа-банк", "исследования", "аналитика"):
                continue
            if len(l_clean) > 8:
                title = l_clean[:120]
                break

    if not title or len(title) < 5:
        title = os.path.splitext(filename)[0].replace("_", " ").title()

    cleaned = clean_text(raw_text)

    return {
        "file_path": os.path.abspath(file_path),
        "filename": filename,
        "file_type": ext,
        "title": title,
        "raw_text": cleaned,
        "content_hash": compute_content_hash(title, cleaned)
    }


def clean_text(text: str) -> str:
    """Очищает текст от мусорных тегов, служебных артефактов и нормализует пробелы."""
    if not text:
        return ""
    text = re.sub(r"<[^>]+>", " ", text)
    text = re.sub(r"http\S+", "", text)
    text = text.replace("«", '"').replace("»", '"').replace("“", '"').replace("”", '"')
    text = text.replace("—", "-").replace("–", "-")
    text = re.sub(r"[ \t]+", " ", text)
    text = re.sub(r"\n\s*\n+", "\n\n", text)
    return text.strip()


def compute_content_hash(title: str, text: str) -> str:
    """Генерирует дедупликационный SHA-256 хеш содержимого."""
    normalized_content = f"{title.strip().lower()}:::{clean_text(text).lower()}"
    return hashlib.sha256(normalized_content.encode("utf-8")).hexdigest()
