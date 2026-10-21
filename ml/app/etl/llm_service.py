import os
import json
from openai import OpenAI

client = OpenAI(api_key=os.environ.get("LLM_API_KEY"))
EMBEDDING_MODEL = "text-embedding-3-small"
LLM_MODEL = "" # Выбранная модель из списка разрешенных


def load_prompt(filename: str) -> str:
    """Загружает текст промпта из внешнего файла."""
    prompt_path = os.path.join(os.path.dirname(__file__), filename)
    with open(prompt_path, "r", encoding="utf-8") as f:
        return f.read()

def extract_document_metadata(title: str, raw_text: str) -> dict:
    """Отправляет текст в LLM для извлечения саммари, тегов и категории."""
    system_instruction = load_prompt("prompt_analyze_doc.txt")

    user_content = f"""
        Заголовок: {title}
        Текст: {raw_text[:4000]}
        """

    response = client.chat.completions.create(
        model=LLM_MODEL,
        messages=[
            {"role": "system", "content": system_instruction},
            {"role": "user", "content": user_content}
        ],
        response_format={"type": "json_object"}
    )

    return json.loads(response.choices[0].message.content)


def generate_embedding(text: str) -> list:
    """Генерирует векторное представление текста."""
    response = client.embeddings.create(
        input=[text],
        model=EMBEDDING_MODEL
    )
    return response.data[0].embedding