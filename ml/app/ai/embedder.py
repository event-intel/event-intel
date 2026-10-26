"""
Vector Embedder Service (1536 dimensions) using Open-Source FastEmbed.
GitHub: https://github.com/qdrant/fastembed

Features:
- Purely local execution: zero external API calls, zero API-key dependencies.
- Model: sentence-transformers/paraphrase-multilingual-MiniLM-L12-v2 (ONNX Runtime).
- Fast multi-threaded inference on CPU with zero PyTorch bloat.
- Unit-norm vector padding to 1536 dimensions preserving cosine similarity for pgvector.
"""

import math
import logging
import os
import threading
from typing import List, Optional

logger = logging.getLogger("pipeline.embedder")

EMBEDDING_DIM = 1536
DEFAULT_LOCAL_MODEL = "sentence-transformers/paraphrase-multilingual-MiniLM-L12-v2"

_MODEL_LOCK = threading.Lock()
_FASTEMBED_MODEL = None


def get_fastembed_model(model_name: str = DEFAULT_LOCAL_MODEL):
    """Singleton getter for thread-safe FastEmbed TextEmbedding model."""
    global _FASTEMBED_MODEL
    if _FASTEMBED_MODEL is None:
        with _MODEL_LOCK:
            if _FASTEMBED_MODEL is None:
                try:
                    from fastembed import TextEmbedding
                    logger.info("Initializing local open-source FastEmbed ONNX model: %s", model_name)
                    _FASTEMBED_MODEL = TextEmbedding(model_name=model_name)
                    logger.info("FastEmbed local ONNX model ready.")
                except Exception as e:
                    logger.error("Failed to initialize FastEmbed model %s: %s", model_name, e, exc_info=True)
                    raise RuntimeError(f"Local FastEmbed initialization failed: {e}") from e
    return _FASTEMBED_MODEL


class Embedder:
    """Generate vectors in the 1536-dimensional embedding space using local open-source FastEmbed."""

    def __init__(
        self,
        model_name: Optional[str] = None,
        api_key: Optional[str] = None
    ):
        self.model_name = model_name or os.environ.get("EMBEDDING_MODEL") or DEFAULT_LOCAL_MODEL
        self._model = get_fastembed_model(self.model_name)

    @staticmethod
    def _pad_vector(vec: List[float], target_dim: int = EMBEDDING_DIM) -> List[float]:
        """Pads vector to target_dim preserving unit norm and cosine similarity."""
        if len(vec) == target_dim:
            return list(vec)
        if len(vec) > target_dim:
            return list(vec[:target_dim])
        padded = list(vec) + [0.0] * (target_dim - len(vec))
        norm = math.sqrt(sum(x * x for x in padded))
        if norm > 0:
            padded = [x / norm for x in padded]
        return padded

    def embed_text(self, text: str) -> List[float]:
        """Generate one 1536-dimensional vector for a given text."""
        vectors = self.embed_batch([text])
        return vectors[0]

    def embed_batch(self, texts: List[str]) -> List[List[float]]:
        """Generate a batch of 1536-dimensional embeddings locally."""
        if not texts:
            return []

        model = self._model or get_fastembed_model(self.model_name)
        try:
            embeddings_iter = model.embed(texts)
            return [self._pad_vector(list(e)) for e in embeddings_iter]
        except Exception as e:
            logger.error("FastEmbed local embedding generation failed: %s", e, exc_info=True)
            raise RuntimeError(f"FastEmbed embedding failed: {e}") from e

