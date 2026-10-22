package feed

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Insight struct {
	ID          uuid.UUID       `json:"id"`
	CompanyID   uuid.UUID       `json:"company_id"`
	Title       string          `json:"title"`
	Summary     string          `json:"summary"`
	Analysis    json.RawMessage `json:"analysis"`
	Sources     json.RawMessage `json:"sources"`
	PublishedAt time.Time       `json:"published_at"`
	CreatedAt   time.Time       `json:"created_at"`
}

type InsightCard struct {
	ID          uuid.UUID `json:"id"`
	CompanyID   uuid.UUID `json:"company_id"`
	Title       string    `json:"title"`
	Summary     string    `json:"summary"`
	PublishedAt time.Time `json:"published_at"`
}

type Page struct {
	Items      []InsightCard `json:"items"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

// HiddenPage — результат ListHidden для модераторского UI.
type HiddenPage struct {
	Items      []HiddenInsight `json:"items"`
	NextCursor string          `json:"next_cursor,omitempty"`
}
