"""
Company Data Client for ML-Pipeline.
Connects to Go Backend Company Service via gRPC
to retrieve corporate client profiles, group links, and counterparty graphs.
"""

import os
import json
import logging
from typing import Dict, Any, Optional

logger = logging.getLogger("pipeline.company_client")


class BackendCompanyClient:
    """
    Клиент для взаимодействия ML-контейнера с Core Go Backend.
    Использует gRPC для межсервисного обмена данными.
    """

    def __init__(self, grpc_target: Optional[str] = None):
        self.grpc_target = grpc_target or os.environ.get("BACKEND_GRPC_ADDR", "localhost:50051")

    def get_company_profile(self, company_id: str) -> Dict[str, Any]:
        """
        Запрашивает у бэкенда профиль компании (ОКВЭД, выручка, банковские продукты, ВЭД).
        Вызывается на старте пайплайна персонализации.
        """
        return self._fetch_via_grpc("GetCompanyProfile", {"synthetic_u": company_id})

    def get_related_companies(self, company_id: str, max_counterparties: int = 15) -> Dict[str, Any]:
        """
        Запрашивает у бэкенда граф связанных компаний для шага гибридного поиска:
        - Участники той же группы компаний (холдинг)
        - Компании, связанные через общих физлиц (SYNTHETIC_F)
        - Топовые контрагенты по объемам платежей (B2B_TRANSACTIONS)
        """
        return self._fetch_via_grpc("GetRelatedCompanies", {
            "synthetic_u": company_id,
            "max_counterparties": max_counterparties
        })

    def _fetch_via_grpc(self, method_name: str, payload: Dict[str, Any]) -> Dict[str, Any]:
        """Выполняет JSON-over-gRPC-вызов к CompanyService."""
        try:
            import grpc
        except ImportError as e:
            raise RuntimeError("CompanyService requires the grpcio package.") from e

        channel = grpc.insecure_channel(self.grpc_target)
        try:
            unary_callable = channel.unary_unary(
                f"/company.CompanyService/{method_name}",
                request_serializer=lambda x: json.dumps(x).encode("utf-8"),
                response_deserializer=lambda x: json.loads(x.decode("utf-8"))
            )
            return unary_callable(payload, timeout=2.0)
        except Exception as e:
            logger.error(
                "CompanyService gRPC method %s failed at %s: %s",
                method_name,
                self.grpc_target,
                e
            )
            raise RuntimeError(f"CompanyService gRPC method {method_name} failed.") from e
        finally:
            channel.close()
