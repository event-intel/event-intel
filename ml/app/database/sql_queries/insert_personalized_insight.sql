-- Сохранение готового персонализированного бизнес-инсайта в таблицу personalized_insights
INSERT INTO personalized_insights (
    id, company_id, document_id, title, event_facts, relevance_reason,
    potential_risks, potential_opportunities, alfa_bank_position,
    recommended_actions, bank_product_offers, sources_grounding,
    relevance_score, ranking_features, model_used, agent_trace_id
)
VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s)
RETURNING id;
