"""
Company Data Client for ML-Pipeline.
Connects to Go Backend Company Service via gRPC (with HTTP REST fallback)
to retrieve corporate client profiles, group links, and counterparty graphs.
"""

import os
import json
import logging
from typing import Dict, Any, List, Optional

logger = logging.getLogger("pipeline.company_client")


class BackendCompanyClient:
    """
    Клиент для взаимодействия ML-контейнера с Core Go Backend.
    Использует gRPC для высокоскоростного межсервисного обмена
    с автоматическим fallback на HTTP/REST API бэкенда.
    """

    def __init__(
        self,
        grpc_target: Optional[str] = None,
        rest_url: Optional[str] = None
    ):
        self.grpc_target = grpc_target or os.environ.get("BACKEND_GRPC_ADDR", "localhost:50051")
        self.rest_url = rest_url or os.environ.get("BACKEND_REST_URL", "http://localhost:8080")
        self._grpc_channel = None

    def get_company_profile(self, company_id: str) -> Dict[str, Any]:
        """
        Запрашивает у бэкенда профиль компании (ОКВЭД, выручка, банковские продукты, ВЭД).
        Вызывается на старте пайплайна персонализации.
        """
        # 1. Попытка через gRPC
        profile = self._fetch_via_grpc("GetCompanyProfile", {"synthetic_u": company_id})
        if profile:
            return profile

        # 2. Попытка через REST API бэкенда
        profile = self._fetch_via_rest(f"/api/v1/companies/{company_id}")
        if profile:
            return profile

        # 3. Синтетический fallback при автономной разработке/тестах
        logger.info(f"Использование дефолтного профиля для {company_id} (бэкенд не ответил)")
        return {
            "synthetic_u": company_id,
            "group_id": "group_alfa_sb",
            "org_type": "КОММ_ОРГ",
            "main_okved_code": "46.51",
            "main_okved_name": "Торговля оптовая компьютерами и периферийными устройствами",
            "revenue_company": 18_500_000_000.0,
            "has_loan": True,
            "has_deposit": True,
            "has_factoring": True,
            "has_leasing": False,
            "fts_flag": True,
            "fts_country_name": "Китай",
            "city": "г. Москва",
            "region": "Московская область",
            "top_counterparty_ids": ["U_144100", "U_89759", "U_161844"]
        }

    def get_related_companies(self, company_id: str, max_counterparties: int = 15) -> Dict[str, Any]:
        """
        Запрашивает у бэкенда граф связанных компаний для шага гибридного поиска:
        - Участники той же группы компаний (холдинг)
        - Компании, связанные через общих физлиц (SYNTHETIC_F)
        - Топовые контрагенты по объемам платежей (B2B_TRANSACTIONS)
        """
        # 1. Попытка через gRPC
        related = self._fetch_via_grpc("GetRelatedCompanies", {
            "synthetic_u": company_id,
            "max_counterparties": max_counterparties
        })
        if related:
            return related

        # 2. Попытка через REST API бэкенда
        related = self._fetch_via_rest(f"/api/v1/companies/{company_id}/related?limit={max_counterparties}")
        if related:
            return related

        # 3. Fallback
        return {
            "primary_company_id": company_id,
            "group_id": "group_alfa_sb",
            "group_company_ids": ["U_144100", "U_89759"],
            "shared_person_company_ids": ["U_40653"],
            "counterparties": [
                {"company_id": "U_144100", "relation_type": "supplier", "transaction_volume": 16157000.0, "transaction_count": 981},
                {"company_id": "U_89759", "relation_type": "buyer", "transaction_volume": 2748000.0, "transaction_count": 4}
            ],
            "all_related_ids": ["U_144100", "U_89759", "U_40653"]
        }

    def _fetch_via_grpc(self, method_name: str, payload: Dict[str, Any]) -> Optional[Dict[str, Any]]:
        """Выполняет gRPC-вызов к бэкенду."""
        try:
            import grpc
            # При наличии установленного grpcio используем канал
            channel = grpc.insecure_channel(self.grpc_target)
            # Сериализация/десериализация JSON-over-gRPC или proto
            unary_callable = channel.unary_unary(
                f"/company.CompanyService/{method_name}",
                request_serializer=lambda x: json.dumps(x).encode("utf-8"),
                response_deserializer=lambda x: json.loads(x.decode("utf-8"))
            )
            response = unary_callable(payload, timeout=2.0)
            return response
        except Exception:
            return None

    def _fetch_via_rest(self, path: str) -> Optional[Dict[str, Any]]:
        """Резервный запрос через HTTP REST API бэкенда."""
        try:
            import urllib.request
            url = f"{self.rest_url}{path}"
            req = urllib.request.Request(url, headers={"Accept": "application/json"})
            with urllib.request.urlopen(req, timeout=2.0) as resp:
                if resp.status == 200:
                    return json.loads(resp.read().decode("utf-8"))
        except Exception:
            return None
        return None
