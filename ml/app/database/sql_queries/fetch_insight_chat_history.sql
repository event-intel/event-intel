SELECT user_message, assistant_message
FROM insight_chat_messages
WHERE insight_id = %s
ORDER BY id ASC;
