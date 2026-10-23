package feed

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Insight struct {
	ID          uuid.UUID       `json:"id"`
	CompanyID   string          `json:"company_id"`
	MLInsightID string          `json:"-"`
	DocumentID  string          `json:"document_id"`
	Title       string          `json:"title"`
	Summary     string          `json:"summary"`
	Analysis    json.RawMessage `json:"analysis"`
	Sources     json.RawMessage `json:"sources"`
	CreatedAt   time.Time       `json:"created_at"`
}

type InsightCard struct {
	ID        uuid.UUID `json:"id"`
	CompanyID string    `json:"company_id"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary"`
}

type Page struct {
	Items      []InsightCard `json:"items"`
	NextCursor string        `json:"next_cursor,omitempty"`
}
