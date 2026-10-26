package feed

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Insight struct {
	ID                     uuid.UUID       `json:"id"`
	CompanyID              string          `json:"company_id"`
	DocumentID             string          `json:"document_id"`
	Title                  string          `json:"title"`
	EventFacts             string          `json:"event_facts"`
	Summary                string          `json:"summary"`
	RelevanceReason        string          `json:"relevance_reason"`
	PotentialRisks         string          `json:"potential_risks"`
	PotentialOpportunities string          `json:"potential_opportunities"`
	AlfaBankPosition       string          `json:"alfa_bank_position"`
	RecommendedActions     json.RawMessage `json:"recommended_actions"`
	BankProductOffers      json.RawMessage `json:"bank_product_offers"`
	SourcesGrounding       json.RawMessage `json:"sources_grounding"`
	RelevanceScore         float64         `json:"relevance_score"`
	RankingFeatures        json.RawMessage `json:"ranking_features"`
	ModelUsed              string          `json:"model_used"`
	AgentTraceID           string          `json:"agent_trace_id"`
	IsVerified             bool            `json:"is_verified"`
	IsOfficialAlfa         bool            `json:"is_official_alfa"`
	UserFeedback           *string         `json:"user_feedback,omitempty"`
	CreatedAt              time.Time       `json:"created_at"`
}

type InsightCard struct {
	ID             uuid.UUID `json:"id"`
	CompanyID      string    `json:"company_id"`
	Title          string    `json:"title"`
	Summary        string    `json:"summary"`
	IsOfficialAlfa bool      `json:"is_official_alfa"`
}

type Page struct {
	Items      []InsightCard `json:"items"`
	NextCursor string        `json:"next_cursor,omitempty"`
}
