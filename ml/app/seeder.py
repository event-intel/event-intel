"""
ML Knowledge Base Seeder.
Populates the unified 'documents' table from data/analytics.

Note:
Company master data, holding relations, and B2B payment transactions
are seeded by the Go Backend seeder (backend/cmd/seeder/main.go) into
the companies, company_person_links, and b2b_transactions tables.
"""

import os
import logging
from .etl.pipeline import ETLPipeline

logging.basicConfig(level=logging.INFO)
logger = logging.getLogger("ml.seeder")


def seed_data(data_dir: str = "data"):
    """
    Загружает и индексирует аналитические материалы Альфа-Банка
    и новостные документы в векторное хранилище ML-сервиса.
    """
    logger.info("Запуск сидирования базы знаний ML-сервиса...")
    pipeline = ETLPipeline()

    analytics_dir = os.path.join(data_dir, "analytics")
    if not os.path.exists(analytics_dir):
        analytics_dir = os.path.join("..", analytics_dir)

    if os.path.exists(analytics_dir):
        res = pipeline.load_analytics_from_directory(dir_path=analytics_dir)
        logger.info(f"Спарсено и загружено аналитических отчетов: {res.get('parsed_reports_count', 0)}")
    else:
        logger.warning(f"Директория {analytics_dir} не найдена.")

    logger.info("Сидирование базы знаний ML успешно завершено.")


if __name__ == "__main__":
    seed_data()
