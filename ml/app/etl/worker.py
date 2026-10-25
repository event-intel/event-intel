"""Background worker that periodically polls configured news feeds."""

import logging
import os
import time

from .pipeline import ETLPipeline
from ..database.connection import connection_lease

logger = logging.getLogger("etl.worker")


def run_worker() -> None:
    raw_interval = os.environ.get("NEWS_POLL_INTERVAL_SECONDS", "3600")
    try:
        interval_seconds = int(raw_interval)
    except ValueError as e:
        raise ValueError("NEWS_POLL_INTERVAL_SECONDS must be a positive integer.") from e
    if interval_seconds <= 0:
        raise ValueError("NEWS_POLL_INTERVAL_SECONDS must be a positive integer.")
    if not os.environ.get("DATABASE_URL"):
        raise RuntimeError("DATABASE_URL is required for the scheduled news worker.")

    pipeline = ETLPipeline()
    with connection_lease() as conn:
        if conn is None:
            raise RuntimeError("The scheduled news worker could not connect to PostgreSQL.")

    logger.info("News worker started; polling interval is %s seconds.", interval_seconds)
    while True:
        try:
            result = pipeline.run_full_sync()
            logger.info(
                "News sync finished: status=%s, processed=%s",
                result.get("status"),
                result.get("processed_documents_count", 0)
            )
        except Exception:
            logger.exception("Scheduled news sync failed.")

        time.sleep(interval_seconds)


if __name__ == "__main__":
    logging.basicConfig(
        level=os.environ.get("LOG_LEVEL", "INFO"),
        format="%(asctime)s [%(levelname)s] %(name)s: %(message)s"
    )
    run_worker()
