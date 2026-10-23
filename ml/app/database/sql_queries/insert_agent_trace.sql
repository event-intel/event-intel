-- Сохранение пошаговой трассировки агента в таблицу agent_execution_traces
INSERT INTO agent_execution_traces (
    trace_id, insight_id, company_id, user_query, step_number,
    agent_role, model_name, input_state, output_state,
    cited_document_ids, tokens_consumed, execution_time_ms
)
VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s)
RETURNING trace_id;
