"""
Agent gRPC Server for ML Personalization & RAG Engine.
Implements the AgentService protobuf contract defined in docs/agent.proto.
Provides high-performance inter-service communication with Core Go Backend.
"""

import os
import json
import logging
import uuid
from concurrent import futures
from typing import Optional

import grpc

from app.pb import agent_pb2, agent_pb2_grpc
from app.database.connection import ConnectionPoolExhausted, connection_lease, load_sql
from app.pipeline.feed_generator import PersonalizedInsightPipeline
from app.server import generate_insight_chat_reply, ChatServiceUnavailable

logger = logging.getLogger("ml.grpc_server")


class AgentServiceImplementation(agent_pb2_grpc.AgentServiceServicer):
    """
    gRPC Servicer, реализующий все методы агента:
    - GeneratePersonalizedFeed
    - SendChatMessage
    - GetExecutionTrace
    """

    def __init__(self, pipeline: Optional[PersonalizedInsightPipeline] = None):
        self.insight_pipeline = pipeline or PersonalizedInsightPipeline()

    def GeneratePersonalizedFeed(
        self,
        request: agent_pb2.PersonalizedFeedRequest,
        context: grpc.ServicerContext
    ) -> agent_pb2.PersonalizedFeedResponse:
        logger.info(
            "gRPC GeneratePersonalizedFeed called: company_id=%s, query=%s, top_n=%d, offset=%d",
            request.company_id,
            request.user_query,
            request.top_n,
            request.offset
        )
        if not request.company_id:
            context.abort(grpc.StatusCode.INVALID_ARGUMENT, "company_id is required")
        if request.offset < 0:
            context.abort(grpc.StatusCode.INVALID_ARGUMENT, "offset must be non-negative")

        try:
            top_n = request.top_n if request.top_n > 0 else 3
            res = self.insight_pipeline.run_personalized_feed_generation(
                company_id=request.company_id,
                user_query=request.user_query or None,
                top_n_insights=top_n,
                offset=request.offset
            )

            insights_proto = []
            for ins in res.get("insights", []):
                actions = [str(a) for a in ins.get("recommended_actions", [])]
                
                offers = [
                    agent_pb2.BankProductOffer(
                        product_name=str(offer.get("product_name", "")),
                        benefit=str(offer.get("benefit", ""))
                    )
                    for offer in ins.get("bank_product_offers", [])
                ]

                sources = [
                    agent_pb2.SourceGrounding(
                        source_name=str(src.get("source_name", "")),
                        url=str(src.get("url", "")),
                        relevance_proof=str(src.get("relevance_proof", ""))
                    )
                    for src in ins.get("sources_grounding", [])
                ]

                features = {
                    str(k): float(v)
                    for k, v in ins.get("ranking_features", {}).items()
                    if isinstance(v, (int, float))
                }

                chat_msgs = [
                    agent_pb2.ChatMessage(
                        role=str(m.get("role", "")),
                        content=str(m.get("content", ""))
                    )
                    for m in ins.get("messages", [])
                ]

                insight_pb = agent_pb2.BusinessInsight(
                    id=str(ins.get("id", "")),
                    document_id=str(ins.get("document_id", "")),
                    title=str(ins.get("title", "")),
                    event_facts=str(ins.get("event_facts", "")),
                    relevance_reason=str(ins.get("relevance_reason", "")),
                    potential_risks=str(ins.get("potential_risks", "")),
                    potential_opportunities=str(ins.get("potential_opportunities", "")),
                    alfa_bank_position=str(ins.get("alfa_bank_position", "")),
                    recommended_actions=actions,
                    bank_product_offers=offers,
                    sources_grounding=sources,
                    relevance_score=float(ins.get("relevance_score") or 0.0),
                    ranking_features=features,
                    trace_id=str(ins.get("trace_id", "")),
                    messages=chat_msgs
                )
                insights_proto.append(insight_pb)

            return agent_pb2.PersonalizedFeedResponse(
                company_id=str(res.get("company_id", request.company_id)),
                company_name=str(res.get("company_name", "")),
                revenue=float(res.get("revenue") or 0.0),
                insights=insights_proto,
                trace_ids=[str(t) for t in res.get("traces", [])],
                execution_time_ms=int(res.get("execution_time_ms") or 0)
            )
        except RuntimeError as e:
            logger.error(f"GeneratePersonalizedFeed unavailable: {e}")
            context.abort(grpc.StatusCode.UNAVAILABLE, str(e))
        except Exception as e:
            logger.error(f"GeneratePersonalizedFeed failed: {e}", exc_info=True)
            context.abort(grpc.StatusCode.INTERNAL, str(e))

    def SendChatMessage(
        self,
        request: agent_pb2.ChatQueryRequest,
        context: grpc.ServicerContext
    ) -> agent_pb2.ChatQueryResponse:
        logger.info(
            "gRPC SendChatMessage called: company_id=%s, insight_id=%s, message=%s",
            request.company_id,
            request.insight_id,
            request.message
        )
        if not request.company_id or not request.insight_id or not request.message:
            context.abort(grpc.StatusCode.INVALID_ARGUMENT, "company_id, insight_id, and message are required")

        try:
            insight_dict = None
            if request.HasField("insight"):
                ins = request.insight
                insight_dict = {
                    "id": ins.id,
                    "document_id": ins.document_id,
                    "title": ins.title,
                    "event_facts": ins.event_facts,
                    "relevance_reason": ins.relevance_reason,
                    "potential_risks": ins.potential_risks,
                    "potential_opportunities": ins.potential_opportunities,
                    "alfa_bank_position": ins.alfa_bank_position,
                    "recommended_actions": list(ins.recommended_actions),
                    "relevance_score": ins.relevance_score,
                }

            history_list = [
                {"role": msg.role, "content": msg.content}
                for msg in request.history
            ]

            result = generate_insight_chat_reply(
                company_id=request.company_id,
                insight_id=request.insight_id,
                message=request.message,
                insight=insight_dict,
                history=history_list
            )
            chat_msgs = [
                agent_pb2.ChatMessage(
                    role=str(m.get("role", "")),
                    content=str(m.get("content", ""))
                )
                for m in result.get("messages", [])
            ]
            return agent_pb2.ChatQueryResponse(
                role=str(result.get("role", "assistant")),
                content=str(result.get("content", "")),
                company_id=str(result.get("company_id", request.company_id)),
                insight_id=str(result.get("insight_id", request.insight_id)),
                messages=chat_msgs
            )
        except LookupError as e:
            context.abort(grpc.StatusCode.NOT_FOUND, str(e))
        except ChatServiceUnavailable as e:
            context.abort(grpc.StatusCode.UNAVAILABLE, str(e))
        except Exception as e:
            logger.error(f"SendChatMessage failed: {e}", exc_info=True)
            context.abort(grpc.StatusCode.INTERNAL, str(e))

    def GetExecutionTrace(
        self,
        request: agent_pb2.TraceRequest,
        context: grpc.ServicerContext
    ) -> agent_pb2.TraceResponse:
        logger.info("gRPC GetExecutionTrace called: trace_id=%s", request.trace_id)
        if not request.trace_id:
            context.abort(grpc.StatusCode.INVALID_ARGUMENT, "trace_id is required")
        try:
            trace_uuid = uuid.UUID(request.trace_id)
        except ValueError:
            context.abort(grpc.StatusCode.INVALID_ARGUMENT, "trace_id must be a UUID")

        trace = None
        storage_unavailable = False
        try:
            with connection_lease(self.insight_pipeline._conn) as conn:
                if conn is None:
                    storage_unavailable = True
                else:
                    with conn.cursor() as cur:
                        cur.execute(load_sql("get_agent_trace.sql"), (str(trace_uuid),))
                        row = cur.fetchone()
                        if row is not None:
                            trace = dict(zip((desc[0] for desc in cur.description), row))
        except ConnectionPoolExhausted as e:
            context.abort(grpc.StatusCode.UNAVAILABLE, str(e))
        except Exception as e:
            logger.error("GetExecutionTrace failed for %s: %s", request.trace_id, e, exc_info=True)
            context.abort(grpc.StatusCode.INTERNAL, "Failed to load execution trace")

        if storage_unavailable:
            context.abort(grpc.StatusCode.UNAVAILABLE, "Trace storage is unavailable")
        if trace is None:
            context.abort(grpc.StatusCode.NOT_FOUND, "Execution trace not found")

        try:
            tokens_consumed = int(trace["tokens_consumed"])
            execution_time_ms = int(trace["execution_time_ms"])
            if tokens_consumed < 0 or execution_time_ms < 0:
                raise ValueError("trace metrics must be non-negative")
        except (TypeError, ValueError) as e:
            logger.error("Execution trace %s has invalid metrics: %s", request.trace_id, e)
            context.abort(grpc.StatusCode.INTERNAL, "Execution trace contains invalid metrics")

        return agent_pb2.TraceResponse(
            trace_id=str(trace["trace_id"]),
            company_id=str(trace["company_id"]),
            step_number=int(trace["step_number"]),
            agent_role=str(trace["agent_role"]),
            model_name=str(trace["model_name"]),
            input_state_json=json.dumps(trace["input_state"], ensure_ascii=False),
            output_state_json=json.dumps(trace["output_state"], ensure_ascii=False),
            tokens_consumed=tokens_consumed,
            execution_time_ms=execution_time_ms
        )


def create_grpc_server(port: int = 50052, max_workers: int = 10) -> grpc.Server:
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=max_workers))
    agent_pb2_grpc.add_AgentServiceServicer_to_server(AgentServiceImplementation(), server)
    server.add_insecure_port(f"0.0.0.0:{port}")
    return server


def run_grpc_server(port: int = 50052):
    server = create_grpc_server(port=port)
    server.start()
    logger.info(f"AgentService gRPC server listening on port {port}")
    server.wait_for_termination()


if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO)
    port = int(os.environ.get("GRPC_PORT", 50052))
    run_grpc_server(port)
