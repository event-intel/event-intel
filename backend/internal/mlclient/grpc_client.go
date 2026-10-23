package mlclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	baseURL    string
	httpClient *http.Server
	client     *http.Client
}

func NewClient(baseURL string) *Client {
	if baseURL == "" {
		baseURL = "http://localhost:8000"
	}
	return &Client{
		baseURL: baseURL,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

type FeedRequest struct {
	CompanyID string `json:"company_id"`
	Query     string `json:"query,omitempty"`
	TopN      int    `json:"top_n,omitempty"`
}

type BankProductOffer struct {
	ProductName string `json:"product_name"`
	Benefit     string `json:"benefit"`
}

type SourceGrounding struct {
	SourceName     string `json:"source_name"`
	URL            string `json:"url"`
	RelevanceProof string `json:"relevance_proof"`
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type BusinessInsight struct {
	ID                     string             `json:"id"`
	DocumentID             string             `json:"document_id"`
	Title                  string             `json:"title"`
	EventFacts             string             `json:"event_facts"`
	RelevanceReason        string             `json:"relevance_reason"`
	PotentialRisks         string             `json:"potential_risks"`
	PotentialOpportunities string             `json:"potential_opportunities"`
	AlfaBankPosition       string             `json:"alfa_bank_position"`
	RecommendedActions     []string           `json:"recommended_actions"`
	BankProductOffers      []BankProductOffer `json:"bank_product_offers"`
	SourcesGrounding       []SourceGrounding  `json:"sources_grounding"`
	RelevanceScore         float64            `json:"relevance_score"`
	RankingFeatures        map[string]float64 `json:"ranking_features"`
	TraceID                string             `json:"trace_id"`
	Messages               []ChatMessage      `json:"messages"`
}

type FeedResponse struct {
	Status          string            `json:"status"`
	CompanyID       string            `json:"company_id"`
	CompanyName     string            `json:"company_name"`
	Revenue         float64           `json:"revenue"`
	InsightsCount   int               `json:"insights_count"`
	Insights        []BusinessInsight `json:"insights"`
	Traces          []string          `json:"traces"`
	ExecutionTimeMs int64             `json:"execution_time_ms"`
}

type ChatRequest struct {
	CompanyID string `json:"company_id"`
	InsightID string `json:"insight_id"`
	Message   string `json:"message"`
}

type ChatResponse struct {
	Role      string        `json:"role"`
	Content   string        `json:"content"`
	CompanyID string        `json:"company_id"`
	InsightID string        `json:"insight_id"`
	Messages  []ChatMessage `json:"messages"`
}

func (c *Client) GetPersonalizedFeed(ctx context.Context, req FeedRequest) (*FeedResponse, error) {
	url := fmt.Sprintf("%s/api/ml/feed/personalized", c.baseURL)
	payloadBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create http request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request to ml service: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ml service error (status %d): %s", resp.StatusCode, string(body))
	}

	var result FeedResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &result, nil
}

func (c *Client) SendChatMessage(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	url := fmt.Sprintf("%s/api/ml/chat/query", c.baseURL)
	payloadBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create http request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request to ml service: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ml service error (status %d): %s", resp.StatusCode, string(body))
	}

	var result ChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &result, nil
}
