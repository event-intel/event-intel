SELECT
    id,
    title,
    event_facts,
    relevance_reason,
    potential_risks,
    potential_opportunities,
    alfa_bank_position,
    recommended_actions,
    bank_product_offers,
    sources_grounding
FROM personalized_insights
WHERE id = %s
  AND company_id = %s;
