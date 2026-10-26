package feed

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) Get(ctx context.Context, insightID uuid.UUID) (Insight, error) {
	query := `
		SELECT i.id, i.company_id, i.document_id, i.title, i.event_facts, i.summary,
		       i.relevance_reason, i.potential_risks, i.potential_opportunities, i.alfa_bank_position,
		       i.recommended_actions, i.bank_product_offers, i.sources_grounding,
		       i.relevance_score, i.ranking_features, i.model_used, i.agent_trace_id, i.is_verified, i.user_feedback,
		       i.created_at,
		       COALESCE((d.source_type = 'bank_analytics' OR d.source_name ILIKE '%альфа%' OR i.sources_grounding::text ILIKE '%альфа%'), false) AS is_official_alfa
		FROM insights i
		LEFT JOIN documents d ON i.document_id = d.id
		WHERE i.id = $1`

	var insight Insight
	err := r.pool.QueryRow(ctx, query, insightID).Scan(
		&insight.ID, &insight.CompanyID, &insight.DocumentID, &insight.Title, &insight.EventFacts, &insight.Summary,
		&insight.RelevanceReason, &insight.PotentialRisks, &insight.PotentialOpportunities, &insight.AlfaBankPosition,
		&insight.RecommendedActions, &insight.BankProductOffers, &insight.SourcesGrounding,
		&insight.RelevanceScore, &insight.RankingFeatures, &insight.ModelUsed, &insight.AgentTraceID, &insight.IsVerified, &insight.UserFeedback,
		&insight.CreatedAt, &insight.IsOfficialAlfa,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		// Fallback for legacy UUIDs generated in earlier versions
		rows, qerr := r.pool.Query(ctx, `SELECT id, company_id, document_id FROM insights`)
		if qerr == nil {
			defer rows.Close()
			for rows.Next() {
				var realID uuid.UUID
				var compID, docID string
				if scanErr := rows.Scan(&realID, &compID, &docID); scanErr == nil {
					leg1 := uuid.NewSHA1(uuid.NameSpaceURL, []byte("event-intel:ml:"+compID+":"+docID))
					leg2 := uuid.NewSHA1(uuid.NameSpaceURL, []byte("event-intel:insight:"+compID+":"+docID))
					leg3 := uuid.NewSHA1(uuid.NameSpaceURL, []byte("event-intel:ml:"+compID+":"+realID.String()))
					if leg1 == insightID || leg2 == insightID || leg3 == insightID {
						rows.Close()
						return r.Get(ctx, realID)
					}
				}
			}
		}
		return Insight{}, ErrNotFound
	}
	return insight, err
}

func (r *PostgresRepository) Upsert(ctx context.Context, insight Insight) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO insights (
			id, company_id, document_id, title, event_facts, summary,
			relevance_reason, potential_risks, potential_opportunities, alfa_bank_position,
			recommended_actions, bank_product_offers, sources_grounding,
			relevance_score, ranking_features, model_used, agent_trace_id, is_verified, user_feedback
		)
		VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10,
			$11::jsonb, $12::jsonb, $13::jsonb,
			$14, $15::jsonb, $16, $17, $18, $19
		)
		ON CONFLICT (company_id, document_id) DO UPDATE SET
			title = EXCLUDED.title,
			event_facts = EXCLUDED.event_facts,
			summary = EXCLUDED.summary,
			relevance_reason = EXCLUDED.relevance_reason,
			potential_risks = EXCLUDED.potential_risks,
			potential_opportunities = EXCLUDED.potential_opportunities,
			alfa_bank_position = EXCLUDED.alfa_bank_position,
			recommended_actions = EXCLUDED.recommended_actions,
			bank_product_offers = EXCLUDED.bank_product_offers,
			sources_grounding = EXCLUDED.sources_grounding,
			relevance_score = EXCLUDED.relevance_score,
			ranking_features = EXCLUDED.ranking_features,
			model_used = EXCLUDED.model_used,
			agent_trace_id = EXCLUDED.agent_trace_id,
			is_verified = EXCLUDED.is_verified,
			user_feedback = EXCLUDED.user_feedback`,
		insight.ID, insight.CompanyID, insight.DocumentID, insight.Title, insight.EventFacts, insight.Summary,
		insight.RelevanceReason, insight.PotentialRisks, insight.PotentialOpportunities, insight.AlfaBankPosition,
		insight.RecommendedActions, insight.BankProductOffers, insight.SourcesGrounding,
		insight.RelevanceScore, insight.RankingFeatures, insight.ModelUsed, insight.AgentTraceID, insight.IsVerified, insight.UserFeedback,
	)
	return err
}

func (r *PostgresRepository) PruneToLimit(ctx context.Context, companyID string, maxCount int) error {
	if maxCount < 0 {
		return nil
	}
	for {
		var total int
		var isSameDate bool
		err := r.pool.QueryRow(ctx, `
			SELECT COUNT(*), COALESCE(MIN(created_at::date) = MAX(created_at::date), true)
			FROM insights
			WHERE company_id = $1`, companyID,
		).Scan(&total, &isSameDate)
		if err != nil {
			return err
		}
		if total <= maxCount {
			return nil
		}

		if !isSameDate {
			// Delete the set of the oldest insights sent on the earliest date
			tag, err := r.pool.Exec(ctx, `
				DELETE FROM insights
				WHERE company_id = $1
				  AND created_at::date = (
				      SELECT MIN(created_at::date)
				      FROM insights
				      WHERE company_id = $1
				  )`, companyID,
			)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return nil
			}
		} else {
			// All insights are on the same date: delete the excess oldest ones
			excess := total - maxCount
			tag, err := r.pool.Exec(ctx, `
				DELETE FROM insights
				WHERE id IN (
					SELECT id FROM insights
					WHERE company_id = $1
					ORDER BY created_at ASC, id ASC
					LIMIT $2
				)`, companyID, excess,
			)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return nil
			}
		}
	}
}

func (r *PostgresRepository) ListByCompany(ctx context.Context, companyID string, offset, limit int) ([]InsightCard, bool, error) {
	query := `
		SELECT i.id, i.company_id, i.title, i.summary,
		       COALESCE((d.source_type = 'bank_analytics' OR d.source_name ILIKE '%альфа%' OR i.sources_grounding::text ILIKE '%альфа%'), false) AS is_official_alfa
		FROM insights i
		LEFT JOIN documents d ON i.document_id = d.id
		WHERE i.company_id = $1
		ORDER BY i.created_at DESC, i.id DESC
		OFFSET $2 LIMIT $3`
	rows, err := r.pool.Query(ctx, query, companyID, offset, limit+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	var cards []InsightCard
	for rows.Next() {
		var card InsightCard
		if err := rows.Scan(&card.ID, &card.CompanyID, &card.Title, &card.Summary, &card.IsOfficialAlfa); err != nil {
			return nil, false, err
		}
		cards = append(cards, card)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(cards) > limit
	if hasMore {
		cards = cards[:limit]
	}
	return cards, hasMore, nil
}

func (r *PostgresRepository) PersistPersonalizedCache(ctx context.Context, companyID string, userID uuid.UUID, queryHash string, position int, insightID uuid.UUID) error {
	query := `
		INSERT INTO personalized_insight_cache (insight_id, company_id, user_id, query_hash, position)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (company_id, user_id, query_hash, position) DO UPDATE SET
			insight_id = EXCLUDED.insight_id,
			created_at = NOW()`

	_, err := r.pool.Exec(ctx, query, insightID, companyID, userID, queryHash, position)
	return err
}

func (r *PostgresRepository) ListPersonalized(ctx context.Context, companyID string, userID uuid.UUID, queryHash string, offset, limit int) ([]InsightCard, bool, error) {
	query := `
		SELECT i.id, i.company_id, i.title, i.summary,
		       COALESCE((d.source_type = 'bank_analytics' OR d.source_name ILIKE '%альфа%' OR i.sources_grounding::text ILIKE '%альфа%'), false) AS is_official_alfa
		FROM insights i
		INNER JOIN personalized_insight_cache pc ON i.id = pc.insight_id
		LEFT JOIN documents d ON i.document_id = d.id
		WHERE pc.company_id = $1 
		  AND pc.user_id = $2 
		  AND pc.query_hash = $3
		ORDER BY pc.position ASC
		OFFSET $4 LIMIT $5`

	rows, err := r.pool.Query(ctx, query, companyID, userID, queryHash, offset, limit+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	var cards []InsightCard
	for rows.Next() {
		var card InsightCard
		if err := rows.Scan(&card.ID, &card.CompanyID, &card.Title, &card.Summary, &card.IsOfficialAlfa); err != nil {
			return nil, false, err
		}
		cards = append(cards, card)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}

	hasMore := len(cards) > limit
	if hasMore {
		cards = cards[:limit]
	}
	return cards, hasMore, nil
}

func (r *PostgresRepository) PrunePersonalizedCache(ctx context.Context, companyID string, userID uuid.UUID, queryHash string, maxCount int) error {
	if maxCount <= 0 {
		return nil
	}

	query := `
		DELETE FROM personalized_insight_cache
		WHERE company_id = $1
		  AND user_id = $2
		  AND query_hash = $3
		  AND position >= $4`

	_, err := r.pool.Exec(ctx, query, companyID, userID, queryHash, maxCount)
	return err
}
