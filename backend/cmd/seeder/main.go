package main

import (
	"context"
	"encoding/csv"
	"io"
	"log"
	"os"
	"strconv"

	"github.com/event-intel/event-intel/backend/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect to db: %v", err)
	}
	defer pool.Close()

	log.Println("Starting database seeding from CSV files...")

	dataDir := "data"
	if _, err := os.Stat(dataDir); os.IsNotExist(err) {
		dataDir = "../data"
	}

	seedCompanies(pool, dataDir+"/df_Uid_data_hack.csv")
	seedPersonLinks(pool, dataDir+"/df_Fid_Uid_link_hack.csv")
	seedTransactions(pool, dataDir+"/df_Uid_payment_hack.csv")
	log.Println("Seeding completed successfully.")
}

func seedCompanies(pool *pgxpool.Pool, filePath string) {
	file, err := os.Open(filePath)
	if err != nil {
		log.Printf("Warning: could not open %s: %v", filePath, err)
		return
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.Comma = ';'

	if _, err := reader.Read(); err != nil {
		log.Fatalf("failed to read CSV header: %v", err)
	}

	count := 0
	ctx := context.Background()

	for {
		record, err := reader.Read()
		if err == io.EOF || count >= 2000 {
			break
		}
		if err != nil {
			log.Printf("error reading CSV row: %v", err)
			continue
		}

		uID := record[0]
		orgType := record[1]
		okfsName := record[2]
		ageGrad := record[3]
		ecoMark := record[4]
		okvedCode := record[5]
		okvedName := record[6]

		var revenue float64
		if len(record) > 20 && record[20] != "" {
			revenue, _ = strconv.ParseFloat(record[20], 64)
		}
		groupID := ""
		if len(record) > 21 {
			groupID = record[21]
		}
		city := ""
		if len(record) > 22 {
			city = record[22]
		}
		region := ""
		if len(record) > 23 {
			region = record[23]
		}

		hasLoan := len(record) > 13 && record[13] == "1.0"
		hasDeposit := len(record) > 15 && record[15] == "1.0"
		hasFactoring := len(record) > 19 && record[19] == "1.0"
		ftsFlag := len(record) > 17 && record[17] == "1.0"
		ftsCountry := ""
		if len(record) > 18 {
			ftsCountry = record[18]
		}

		query := `
		INSERT INTO companies (
			synthetic_u, group_id, org_type, okfs_name,
			company_age_gradation, eco_mark_label, main_okved_code,
			main_okved_name, revenue_company, has_loan, has_deposit,
			has_factoring, fts_flag, fts_country_name, city, region
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		ON CONFLICT (synthetic_u) DO UPDATE SET
			revenue_company = EXCLUDED.revenue_company;
		`

		_, err = pool.Exec(ctx, query,
			uID, groupID, orgType, okfsName,
			ageGrad, ecoMark, okvedCode,
			okvedName, revenue, hasLoan, hasDeposit,
			hasFactoring, ftsFlag, ftsCountry, city, region,
		)
		if err != nil {
			log.Printf("Note: insert skipped (ensure migrations are up): %v", err)
			break
		}
		count++
	}

	log.Printf("Successfully processed %d company rows into companies table.", count)
}

func seedPersonLinks(pool *pgxpool.Pool, filePath string) {
	file, err := os.Open(filePath)
	if err != nil {
		log.Printf("Warning: could not open %s: %v", filePath, err)
		return
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.Comma = ';'
	if _, err := reader.Read(); err != nil {
		return
	}

	count := 0
	ctx := context.Background()

	for {
		record, err := reader.Read()
		if err == io.EOF || count >= 2000 {
			break
		}
		if err != nil || len(record) < 4 {
			continue
		}

		fID := record[0]
		city := record[1]
		rc := record[2]
		uID := record[3]

		query := `
		INSERT INTO company_person_links (synthetic_f, synthetic_u, city_name, rc_name)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (synthetic_f, synthetic_u) DO NOTHING;
		`
		if _, err := pool.Exec(ctx, query, fID, uID, city, rc); err == nil {
			count++
		}
	}
	log.Printf("Successfully processed %d company-person links.", count)
}

func seedTransactions(pool *pgxpool.Pool, filePath string) {
	file, err := os.Open(filePath)
	if err != nil {
		log.Printf("Warning: could not open %s: %v", filePath, err)
		return
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.Comma = ';'
	if _, err := reader.Read(); err != nil {
		return
	}

	count := 0
	ctx := context.Background()

	for {
		record, err := reader.Read()
		if err == io.EOF || count >= 3000 {
			break
		}
		if err != nil || len(record) < 4 {
			continue
		}

		beneficiary := record[0]
		payer := record[1]
		payAmt, _ := strconv.ParseFloat(record[2], 64)
		payCnt, _ := strconv.Atoi(record[3])

		query := `
		INSERT INTO b2b_transactions (payer_id, beneficiary_id, pay_amt, pay_cnt)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (payer_id, beneficiary_id) DO NOTHING;
		`
		if _, err := pool.Exec(ctx, query, payer, beneficiary, payAmt, payCnt); err == nil {
			count++
		}
	}
	log.Printf("Successfully processed %d B2B transactions.", count)
}
