-- Получение записи аудиторской трассировки по ее идентификатору
SELECT *
FROM agent_execution_traces
WHERE trace_id = %s;
