package feed

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	agentpb "github.com/event-intel/event-intel/backend/internal/mlclient/pb"
	"github.com/google/uuid"
)

const (
	DefaultLimit          = 20
	MaxLimit              = 100
	MaxInsightsPerCompany = 100
)

var (
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
)

type CompanyAccess interface {
	HasAccess(ctx context.Context, userID uuid.UUID, companyID string) (bool, error)
}

type Repository interface {
	Get(ctx context.Context, insightID uuid.UUID) (Insight, error)
	Upsert(ctx context.Context, insight Insight) error
	PruneToLimit(ctx context.Context, companyID string, maxCount int) error
	ListByCompany(ctx context.Context, companyID string, offset, limit int) ([]InsightCard, bool, error)

	PersistPersonalizedCache(ctx context.Context, companyID string, userID uuid.UUID, queryHash string, position int, insightID uuid.UUID) error
	ListPersonalized(ctx context.Context, companyID string, userID uuid.UUID, queryHash string, offset, limit int) ([]InsightCard, bool, error)
	PrunePersonalizedCache(ctx context.Context, companyID string, userID uuid.UUID, queryHash string, maxCount int) error
}

type MLClient interface {
	PersonalizedFeed(context.Context, string, string, int32, int32) (*agentpb.PersonalizedFeedResponse, error)
}

type Service struct {
	repo   Repository
	access CompanyAccess
	ml     MLClient
}

func NewService(repo Repository, access CompanyAccess, ml MLClient) *Service {
	return &Service{repo: repo, access: access, ml: ml}
}

func hashQuery(query string) string {
	h := sha256.Sum256([]byte(query))
	return hex.EncodeToString(h[:8]) // первые 8 байт = 16 hex символов
}

func (s *Service) List(ctx context.Context, userID uuid.UUID, companyID, userQuery, cursorText string, limit int) (Page, error) {
	if limit < 1 || limit > MaxLimit {
		return Page{}, ErrInvalidInput
	}
	cursor, err := decodeCursor(cursorText)
	if err != nil {
		return Page{}, ErrInvalidInput
	}

	allowed, err := s.access.HasAccess(ctx, userID, companyID)
	if err != nil {
		return Page{}, fmt.Errorf("check company access: %w", err)
	}
	if !allowed {
		return Page{}, ErrNotFound
	}

	queryHash := hashQuery(userQuery)

	if cursor.Offset > 0 {
		if page, ok := s.cachedPage(ctx, companyID, userID, userQuery, queryHash, cursor.Offset, limit); ok && len(page.Items) > 0 {
			return page, nil
		}
	}

	response, err := s.ml.PersonalizedFeed(ctx, companyID, userQuery, int32(limit+1), int32(cursor.Offset))
	if err != nil {
		if page, ok := s.cachedPage(ctx, companyID, userID, userQuery, queryHash, cursor.Offset, limit); ok {
			return page, nil
		}
		return Page{}, fmt.Errorf("request personalized feed: %w", err)
	}

	if response == nil || (response.CompanyId != "" && response.CompanyId != companyID) {
		return Page{}, fmt.Errorf("personalized feed returned mismatched company")
	}
	if len(response.Insights) == 0 {
		if page, ok := s.cachedPage(ctx, companyID, userID, userQuery, queryHash, cursor.Offset, limit); ok {
			return page, nil
		}
	}

	items := make([]InsightCard, 0, len(response.Insights))
	for i, generated := range response.Insights {
		card, err := s.persistGeneratedInsight(ctx, companyID, generated)
		if err != nil {
			return Page{}, err
		}

		cacheErr := s.repo.PersistPersonalizedCache(ctx, companyID, userID, queryHash, cursor.Offset+i, card.ID)
		if cacheErr != nil {
			log.Printf("failed to persist personalized cache: %v", cacheErr)
		}

		items = append(items, card)
	}

	_ = s.repo.PruneToLimit(ctx, companyID, MaxInsightsPerCompany)

	cacheLimit := MaxInsightsPerCompany
	if len(response.Insights) <= limit {
		cacheLimit = cursor.Offset + len(response.Insights)
	}
	_ = s.repo.PrunePersonalizedCache(ctx, companyID, userID, queryHash, cacheLimit)

	page := Page{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		page.NextCursor = encodeCursor(Cursor{Offset: cursor.Offset + limit})
	}
	return page, nil
}

func (s *Service) ListCached(ctx context.Context, userID uuid.UUID, companyID, userQuery, cursorText string, limit int) (Page, error) {
	if limit < 1 || limit > MaxLimit {
		return Page{}, ErrInvalidInput
	}
	cursor, err := decodeCursor(cursorText)
	if err != nil {
		return Page{}, ErrInvalidInput
	}
	allowed, err := s.access.HasAccess(ctx, userID, companyID)
	if err != nil {
		return Page{}, fmt.Errorf("check company access: %w", err)
	}
	if !allowed {
		return Page{}, ErrNotFound
	}
	if page, ok := s.cachedPage(ctx, companyID, userID, userQuery, hashQuery(userQuery), cursor.Offset, limit); ok {
		return page, nil
	}
	return Page{Items: []InsightCard{}}, nil
}

func (s *Service) cachedPage(ctx context.Context, companyID string, userID uuid.UUID, userQuery, queryHash string, offset, limit int) (Page, bool) {
	cards, hasMore, err := s.repo.ListPersonalized(ctx, companyID, userID, queryHash, offset, limit)
	personalizedCards, personalizedHasMore := cards, hasMore
	if strings.TrimSpace(userQuery) != "" {
		if err == nil && len(personalizedCards) > 0 {
			return pageFromCards(personalizedCards, personalizedHasMore, offset, limit), true
		}
		return Page{}, false
	}
	cards, hasMore, err = s.repo.ListByCompany(ctx, companyID, offset, limit)
	if err == nil && len(cards) > len(personalizedCards) {
		return pageFromCards(cards, hasMore, offset, limit), true
	}
	if len(personalizedCards) > 0 {
		return pageFromCards(personalizedCards, personalizedHasMore, offset, limit), true
	}
	return Page{}, false
}

func pageFromCards(cards []InsightCard, hasMore bool, offset, limit int) Page {
	page := Page{Items: cards}
	if hasMore {
		page.NextCursor = encodeCursor(Cursor{Offset: offset + limit})
	}
	return page
}

func (s *Service) persistGeneratedInsight(ctx context.Context, companyID string, generated *agentpb.BusinessInsight) (InsightCard, error) {
	if generated == nil || strings.TrimSpace(generated.Title) == "" {
		return InsightCard{}, fmt.Errorf("personalized feed contains an insight without a title")
	}
	eventFacts := strings.TrimSpace(generated.EventFacts)
	if eventFacts == "" {
		return InsightCard{}, fmt.Errorf("personalized insight %q has no event_facts", generated.Id)
	}
	var insightID uuid.UUID
	if parsed, err := uuid.Parse(strings.TrimSpace(generated.Id)); err == nil {
		insightID = parsed
	} else {
		docID := strings.TrimSpace(generated.DocumentId)
		if docID == "" {
			docID = strings.TrimSpace(generated.Id)
		}
		if docID == "" {
			return InsightCard{}, fmt.Errorf("personalized insight %q has no stable identifier", generated.Title)
		}
		identity := companyID + ":" + docID
		insightID = uuid.NewSHA1(uuid.NameSpaceDNS, []byte(identity))
	}
	sources, err := json.Marshal(generated.SourcesGrounding)
	if err != nil || string(sources) == "null" {
		sources = []byte("[]")
	}
	actions, err := json.Marshal(generated.RecommendedActions)
	if err != nil || string(actions) == "null" {
		actions = []byte("[]")
	}
	offers, err := json.Marshal(generated.BankProductOffers)
	if err != nil || string(offers) == "null" {
		offers = []byte("[]")
	}
	features, err := json.Marshal(generated.RankingFeatures)
	if err != nil || string(features) == "null" {
		features = []byte("{}")
	}

	insight := Insight{
		ID:                     insightID,
		CompanyID:              companyID,
		DocumentID:             generated.DocumentId,
		Title:                  generated.Title,
		EventFacts:             eventFacts,
		Summary:                eventFacts,
		RelevanceReason:        generated.RelevanceReason,
		PotentialRisks:         generated.PotentialRisks,
		PotentialOpportunities: generated.PotentialOpportunities,
		AlfaBankPosition:       generated.AlfaBankPosition,
		RecommendedActions:     actions,
		BankProductOffers:      offers,
		SourcesGrounding:       sources,
		RelevanceScore:         generated.RelevanceScore,
		RankingFeatures:        features,
		ModelUsed:              "alfa-agent",
		AgentTraceID:           generated.TraceId,
		IsVerified:             true,
	}
	if err := s.repo.Upsert(ctx, insight); err != nil {
		return InsightCard{}, fmt.Errorf("save ML insight %s: %w", insightID, err)
	}
	_ = s.repo.PruneToLimit(ctx, companyID, MaxInsightsPerCompany)
	isOfficialAlfa := strings.Contains(strings.ToLower(string(sources)), "альфа") || strings.Contains(strings.ToLower(string(sources)), "alfa")
	return InsightCard{
		ID:             insightID,
		CompanyID:      companyID,
		Title:          insight.Title,
		Summary:        insight.Summary,
		IsOfficialAlfa: isOfficialAlfa,
	}, nil
}

func (s *Service) Get(ctx context.Context, userID, insightID uuid.UUID) (Insight, error) {
	insight, err := s.repo.Get(ctx, insightID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Insight{}, ErrNotFound
		}
		return Insight{}, fmt.Errorf("get insight: %w", err)
	}
	allowed, err := s.access.HasAccess(ctx, userID, insight.CompanyID)
	if err != nil {
		return Insight{}, fmt.Errorf("check company access: %w", err)
	}
	if !allowed {
		return Insight{}, ErrNotFound
	}
	return insight, nil
}

type Cursor struct {
	Offset int
}

type cursorPayload struct {
	Offset int `json:"offset"`
}

func encodeCursor(c Cursor) string {
	data, _ := json.Marshal(cursorPayload{Offset: c.Offset})
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeCursor(value string) (*Cursor, error) {
	if value == "" {
		return &Cursor{}, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, err
	}
	var p cursorPayload
	if err := json.Unmarshal(data, &p); err != nil || p.Offset < 0 {
		return nil, errors.New("invalid cursor")
	}
	return &Cursor{Offset: p.Offset}, nil
}
