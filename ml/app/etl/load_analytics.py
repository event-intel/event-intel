"""
Script to load and parse real Alfa-Bank analytical reports from data/analytics
and populate the bank_analytics_reports table.
"""

import sys
import os
import json
import logging

logging.basicConfig(level=logging.INFO, format="%(asctime)s [%(levelname)s] %(name)s: %(message)s")
logger = logging.getLogger("load_analytics")

# Добавление корневой директории ml в sys.path
sys.path.insert(0, os.path.abspath(os.path.join(os.path.dirname(__file__), "../..")))

from app.etl.pipeline import ETLPipeline


def main():
    analytics_dir = "data/analytics"
    if not os.path.exists(analytics_dir):
        analytics_dir = os.path.join("..", analytics_dir)
    if not os.path.exists(analytics_dir):
        analytics_dir = os.path.join("../..", analytics_dir)

    logger.info(f"Загрузка и парсинг аналитики Альфа-Банка из каталога: {analytics_dir}...")
    pipeline = ETLPipeline()
    result = pipeline.load_analytics_from_directory(dir_path=analytics_dir, delete_seeds=True)

    print("\n" + "=" * 80)
    print("РЕЗУЛЬТАТЫ ПАРСИНГА АНАЛИТИЧЕСКИХ ОТЧЕТОВ АЛЬФА-БАНКА")
    print("=" * 80)
    print(f"Статус: {result['status']}")
    print(f"Статические seed-новости удалены: {result['seed_news_deleted']}")
    print(f"Успешно спарсено и загружено отчетов: {result['parsed_reports_count']}\n")

    for idx, rep in enumerate(result["reports"], start=1):
        print(f"[{idx}] {rep['title']}")
        print(f"    Дата публикации: {rep['release_date']} | Тип: {rep['analytics_type']} | Топик: {rep['topic']}")
        print(f"    Макро-индикаторы: {json.dumps(rep['macro_indicators'], ensure_ascii=False)}")
        print(f"    Выводы: {rep['key_findings'][:150]}...")
        print(f"    Позиция банка: {rep['bank_official_stance'][:150]}...")
        print(f"    Рекомендованные продукты: {', '.join(rep['recommended_banking_products'])}")
        print("-" * 80)


if __name__ == "__main__":
    main()
