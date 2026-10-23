-- Stores completed chat exchanges associated with a personalized insight.
CREATE TABLE IF NOT EXISTS insight_chat_messages (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    insight_id UUID NOT NULL REFERENCES personalized_insights(id) ON DELETE CASCADE,
    user_message TEXT NOT NULL,
    assistant_message TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_insight_chat_messages_insight_id_id
    ON insight_chat_messages(insight_id, id);
