# ====================================================================
# Dockerfile for Alfa-Bank Hackathon ML Engine & ETL Service
# ====================================================================
FROM python:3.12-slim

WORKDIR /app

# Install system dependencies for psycopg2 and build tools
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    libpq-dev \
    curl \
    && rm -rf /var/lib/apt/lists/*

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

# Pre-download FastEmbed multilingual ONNX model at build time to prevent request latency
RUN python3 -c "from fastembed import TextEmbedding; list(TextEmbedding('sentence-transformers/paraphrase-multilingual-MiniLM-L12-v2').embed(['warmup']))"

# Copy source code
COPY app/ /app/app/
COPY migrations/ /app/migrations/

ENV PYTHONPATH=/app
ENV PORT=8000
EXPOSE 8000

CMD ["python3", "-m", "app.server"]
