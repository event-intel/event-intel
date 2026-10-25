package chat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/event-intel/event-intel/backend/internal/feed"
	"github.com/google/uuid"
)

// StreamEvent — событие потоковой генерации ответа ассистента.
// Дельты идут до финального события Done (с полным текстом и сохранённым
// Exchange); Err может прийти в любой момент.
type StreamEvent struct {
	Delta    string
	Content  string
	Done     bool
	Err      error
	Exchange *Exchange
}

// StreamGenerator — потоковый аналог Conversation.
type StreamGenerator interface {
	StreamGenerate(ctx context.Context, insight feed.Insight, conversationID uuid.UUID, message string, history []Message) (<-chan StreamEvent, error)
}

// MLStreamClient вызывает POST /api/ml/chat/stream у ML-сервиса (FastAPI SSE)
// и превращает поток событий delta/done/error в канал StreamEvent.
// HTTP вместо gRPC: сервер-стриминг потребовал бы регенерации proto-кода,
// а ML и так держит HTTP-сервер рядом с gRPC.
type MLStreamClient struct {
	baseURL string
	http    *http.Client
}

func NewMLStreamClient(baseURL string) *MLStreamClient {
	return &MLStreamClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{},
	}
}

func (c *MLStreamClient) StreamGenerate(
	ctx context.Context,
	insight feed.Insight,
	conversationID uuid.UUID,
	message string,
	history []Message,
) (<-chan StreamEvent, error) {
	payload := map[string]any{
		"company_id": insight.CompanyID,
		"insight_id": insight.ID.String(),
		"message":    message,
		"insight":    mlInsightPayload(insight),
		"history":    mlHistoryPayload(history),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal ml stream request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/ml/chat/stream", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build ml stream request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call ml chat stream: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("ml chat stream returned status %d", resp.StatusCode)
	}

	events := make(chan StreamEvent, 16)
	go func() {
		defer close(events)
		defer resp.Body.Close()
		parseMLStream(resp.Body, events)
	}()
	return events, nil
}

// parseMLStream разбирает SSE-поток ML: строки "event: <name>" + "data: <json>".
// done/error завершают поток, остальные события — дельты.
func parseMLStream(body io.Reader, events chan<- StreamEvent) {
	scanner := bufio.NewScanner(body)
	// done содержит полный ответ ассистента — даём строке до 1 МБ.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var eventName string
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "event:"):
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			name := eventName
			eventName = ""
			if data == "" {
				continue
			}
			switch name {
			case "delta":
				var payload struct {
					Text string `json:"text"`
				}
				if err := json.Unmarshal([]byte(data), &payload); err == nil && payload.Text != "" {
					events <- StreamEvent{Delta: payload.Text}
				}
			case "done":
				var payload struct {
					Content string `json:"content"`
				}
				if err := json.Unmarshal([]byte(data), &payload); err == nil {
					events <- StreamEvent{Done: true, Content: payload.Content}
					return
				}
			case "error":
				var payload struct {
					Message string `json:"message"`
				}
				if err := json.Unmarshal([]byte(data), &payload); err == nil {
					events <- StreamEvent{Err: errors.New(payload.Message)}
					return
				}
			}
		}
	}
}

// mlInsightPayload — компактный слепок инсайта для промпта ML
// (ключи совпадают с ml/app/server.py ChatStreamRequest.insight).
func mlInsightPayload(ins feed.Insight) map[string]any {
	payload := map[string]any{
		"id":                      ins.ID.String(),
		"document_id":             ins.DocumentID,
		"title":                   ins.Title,
		"event_facts":             ins.EventFacts,
		"relevance_reason":        ins.RelevanceReason,
		"potential_risks":         ins.PotentialRisks,
		"potential_opportunities": ins.PotentialOpportunities,
		"alfa_bank_position":      ins.AlfaBankPosition,
	}
	var actions []string
	if err := json.Unmarshal(ins.RecommendedActions, &actions); err == nil && len(actions) > 0 {
		payload["recommended_actions"] = actions
	}
	return payload
}

func mlHistoryPayload(history []Message) []map[string]string {
	items := make([]map[string]string, 0, len(history))
	for _, h := range history {
		items = append(items, map[string]string{"role": h.Role, "content": h.Content})
	}
	return items
}

// AddMessageStream — потоковый аналог AddMessage с теми же гарантиями:
// валидация и лимиты проверяются синхронно (ошибки уходят обычным JSON
// ДО старта SSE), сообщение пользователя персистится до генерации,
// ответ ассистента персистится после завершения стрима.
func (s *Service) AddMessageStream(ctx context.Context, userID, threadID uuid.UUID, content string) (<-chan StreamEvent, error) {
	content = strings.TrimSpace(content)
	if content == "" || !utf8.ValidString(content) || utf8.RuneCountInString(content) > MaxMessageRunes {
		return nil, ErrInvalidInput
	}
	thread, err := s.authorizeThread(ctx, userID, threadID)
	if err != nil {
		return nil, err
	}
	count, err := s.repo.CountMessages(ctx, threadID)
	if err != nil {
		return nil, fmt.Errorf("count messages: %w", err)
	}
	if count >= MaxMessagesPerThread {
		return nil, ErrMessageLimitReached
	}
	insight, err := s.insights.Get(ctx, userID, thread.InsightID)
	if err != nil {
		if errors.Is(err, feed.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("load insight: %w", err)
	}
	fullHistory, _, _ := s.repo.ListMessages(ctx, threadID, 0, MaxHistoryFetch)
	history := trimHistory(fullHistory, MaxHistoryMessages)

	// Persist-first: сбой LLM не должен терять ввод пользователя.
	userMsg := Message{ID: uuid.New(), ThreadID: threadID, Role: "user", Content: content, CreatedAt: s.now().UTC()}
	if err := s.repo.SaveMessage(ctx, userMsg); err != nil {
		return nil, fmt.Errorf("save user chat message to db: %w", err)
	}

	events := make(chan StreamEvent, 16)
	go s.streamAnswer(ctx, threadID, insight, content, history, userMsg, events)
	return events, nil
}

// streamAnswer ведёт поток ответа: дельты пробрасываются в events,
// финальный текст валидируется и персистится как сообщение ассистента.
// Если стрим недоступен или упал до первого токена — fallback на
// синхронный Conversation.Generate (существующий gRPC-контракт).
func (s *Service) streamAnswer(ctx context.Context, threadID uuid.UUID, insight feed.Insight, content string, history []Message, userMsg Message, events chan<- StreamEvent) {
	defer close(events)

	answer := s.tryStream(ctx, threadID, insight, content, history, events)
	if answer == "" {
		generated, err := s.conversation.Generate(ctx, insight, threadID, content, history)
		if err != nil {
			events <- StreamEvent{Err: err}
			return
		}
		answer = strings.TrimSpace(generated)
		events <- StreamEvent{Delta: answer}
	}

	answer = strings.TrimSpace(answer)
	if answer == "" || !utf8.ValidString(answer) || utf8.RuneCountInString(answer) > MaxAnswerRunes {
		events <- StreamEvent{Err: fmt.Errorf("generate answer: invalid generator output")}
		return
	}

	assistantMsg := Message{ID: uuid.New(), ThreadID: threadID, Role: "assistant", Content: answer, CreatedAt: userMsg.CreatedAt.Add(time.Microsecond)}
	if err := s.repo.SaveMessage(ctx, assistantMsg); err != nil {
		events <- StreamEvent{Err: fmt.Errorf("save assistant chat message to db: %w", err)}
		return
	}
	events <- StreamEvent{
		Done:     true,
		Content:  answer,
		Exchange: &Exchange{User: userMsg, Assistant: assistantMsg},
	}
}

// tryStream отдаёт полный текст ответа из стрима или "" — если стрим не
// удался ДО первого токена (тогда вызывающий уходит в fallback). Ошибки
// середины стрима пробрасываются в events, накопленный текст сохраняется.
func (s *Service) tryStream(ctx context.Context, threadID uuid.UUID, insight feed.Insight, content string, history []Message, events chan<- StreamEvent) string {
	if s.stream == nil {
		return ""
	}
	genEvents, err := s.stream.StreamGenerate(ctx, insight, threadID, content, history)
	if err != nil {
		return ""
	}

	var sb strings.Builder
	for ev := range genEvents {
		switch {
		case ev.Err != nil:
			if sb.Len() == 0 {
				// Ни одного токена не показали — можно молча уйти в fallback.
				return ""
			}
			// Частичный ответ уже показан: сохраняем его, ошибку сообщаем.
			events <- StreamEvent{Err: ev.Err}
			return strings.TrimSpace(sb.String())
		case ev.Delta != "":
			sb.WriteString(ev.Delta)
			events <- StreamEvent{Delta: ev.Delta}
		case ev.Done:
			if content := strings.TrimSpace(ev.Content); content != "" {
				return content
			}
			if sb.Len() > 0 {
				return strings.TrimSpace(sb.String())
			}
			return ""
		}
	}
	if sb.Len() > 0 {
		return strings.TrimSpace(sb.String())
	}
	return ""
}
