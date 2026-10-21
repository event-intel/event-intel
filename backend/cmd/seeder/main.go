package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/event-intel/event-intel/backend/internal/config"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	companyText := flag.String("company-id", "", "existing company UUID that will own demonstration insights")
	flag.Parse()
	companyID, err := uuid.Parse(*companyText)
	if err != nil {
		fmt.Fprintln(os.Stderr, "-company-id must be an existing company UUID")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal("connect to database: ", err)
	}
	defer pool.Close()
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM companies WHERE id = $1)`, companyID).Scan(&exists); err != nil {
		log.Fatal("check company: ", err)
	}
	if !exists {
		log.Fatal("company does not exist")
	}

	type demoInsight struct {
		key, title, summary, analysis, sources string
	}
	items := []demoInsight{
		{
			key: "rates", title: "[Демо] Изменение стоимости финансирования",
			summary:  "Демонстрационный инсайт о возможном влиянии процентных ставок на компанию.",
			analysis: `{"demo":true,"impact":"Требуется проверка на реальных данных"}`,
			sources:  `[{"title":"Демонстрационный источник","url":"https://example.com/demo-rates"}]`,
		},
		{
			key: "logistics", title: "[Демо] Риски в цепочке поставок",
			summary:  "Демонстрационный инсайт о возможных логистических задержках.",
			analysis: `{"demo":true,"impact":"Не является реальной аналитикой"}`,
			sources:  `[{"title":"Демонстрационный источник","url":"https://example.com/demo-logistics"}]`,
		},
	}
	for index, item := range items {
		id := uuid.NewSHA1(uuid.NameSpaceURL, []byte("event-intel:demo:"+companyID.String()+":"+item.key))
		publishedAt := time.Date(2026, time.October, 1-index, 12, 0, 0, 0, time.UTC)
		if _, err := pool.Exec(ctx, `
			INSERT INTO insights (id, company_id, title, summary, analysis, sources, published_at)
			VALUES ($1, $2, $3, $4, $5::jsonb, $6::jsonb, $7)
			ON CONFLICT (id) DO UPDATE SET
				title = EXCLUDED.title,
				summary = EXCLUDED.summary,
				analysis = EXCLUDED.analysis,
				sources = EXCLUDED.sources,
				published_at = EXCLUDED.published_at
			WHERE insights.company_id = EXCLUDED.company_id`,
			id, companyID, item.title, item.summary, item.analysis, item.sources, publishedAt,
		); err != nil {
			log.Fatal("insert demonstration insight: ", err)
		}
	}
	log.Printf("demonstration insights are available for company %s", companyID)
}
