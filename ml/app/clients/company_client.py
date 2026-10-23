"""
Company Data Client for ML-Pipeline.
Connects to Go Backend Company Service via standard Protobuf gRPC
to retrieve corporate client profiles, group links, and counterparty graphs.
"""

import os
import logging
from typing import Dict, Any, Optional
from google.protobuf.json_format import MessageToDict

logger = logging.getLogger("pipeline.company_client")


class BackendCompanyClient:
    """
    Клиент для взаимодействия ML-контейнера с Core Go Backend.
    Использует стандартный Protobuf gRPC для межсервисного обмена данными.
    """

    def __init__(self, grpc_target: Optional[str] = None):
        self.grpc_target = grpc_target or os.environ.get("BACKEND_GRPC_ADDR", "localhost:50051")

    def get_company_profile(self, company_id: str) -> Dict[str, Any]:
        """
        Запрашивает у бэкенда профиль компании (ОКВЭД, выручка, банковские продукты, ВЭД).
        Вызывается на старте пайплайна персонализации.
        """
        try:
            import grpc
            from app.pb import company_pb2, company_pb2_grpc
        except ImportError as e:
            raise RuntimeError("CompanyService requires grpcio and protobuf packages.") from e

        channel = grpc.insecure_channel(self.grpc_target)
        try:
            stub = company_pb2_grpc.CompanyServiceStub(channel)
            request = company_pb2.CompanyProfileRequest(synthetic_u=company_id)
            response = stub.GetCompanyProfile(request, timeout=5.0)
            return MessageToDict(response, preserving_proto_field_name=True)
        except Exception as e:
            logger.error(
                "CompanyService gRPC method GetCompanyProfile failed at %s for %s: %s",
                self.grpc_target,
                company_id,
                e
            )
            raise RuntimeError(f"CompanyService gRPC method GetCompanyProfile failed for {company_id}.") from e
        finally:
            channel.close()

    def get_related_companies(self, company_id: str, max_counterparties: int = 15) -> Dict[str, Any]:
        """
        Запрашивает у бэкенда граф связанных компаний для шага гибридного поиска:
        - Участники той же группы компаний (холдинг)
        - Компании, связанные через общих физлиц (SYNTHETIC_F)
        - Топовые контрагенты по объемам платежей (B2B_TRANSACTIONS)
        """
        try:
            import grpc
            from app.pb import company_pb2, company_pb2_grpc
        except ImportError as e:
            raise RuntimeError("CompanyService requires grpcio and protobuf packages.") from e

        channel = grpc.insecure_channel(self.grpc_target)
        try:
            stub = company_pb2_grpc.CompanyServiceStub(channel)
            request = company_pb2.RelatedCompaniesRequest(
                synthetic_u=company_id,
                max_counterparties=max_counterparties
            )
            response = stub.GetRelatedCompanies(request, timeout=5.0)
            return MessageToDict(response, preserving_proto_field_name=True)
        except Exception as e:
            logger.error(
                "CompanyService gRPC method GetRelatedCompanies failed at %s for %s: %s",
                self.grpc_target,
                company_id,
                e
            )
            raise RuntimeError(f"CompanyService gRPC method GetRelatedCompanies failed for {company_id}.") from e
        finally:
            channel.close()
