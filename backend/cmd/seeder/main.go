package main

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/event-intel/event-intel/backend/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	companyLimit = 2000
	linkLimit    = 2000
	paymentLimit = 3000
)

func main() {
	dataDir := flag.String("data-dir", "", "directory containing the three source CSV files")
	flag.Parse()

	dir, err := resolveDataDir(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal("connect to database: ", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatal("ping database: ", err)
	}

	companyIDs, err := seedCompanies(ctx, pool, filepath.Join(dir, "df_Uid_data_hack.csv"))
	if err != nil {
		log.Fatal("seed companies: ", err)
	}
	links, err := seedPersonLinks(ctx, pool, filepath.Join(dir, "df_Fid_Uid_link_hack.csv"), companyIDs)
	if err != nil {
		log.Fatal("seed company-person links: ", err)
	}
	payments, err := seedTransactions(ctx, pool, filepath.Join(dir, "df_Uid_payment_hack.csv"), companyIDs)
	if err != nil {
		log.Fatal("seed transactions: ", err)
	}
	log.Printf("seeded %d companies, %d person links, %d transactions", len(companyIDs), links, payments)
}

func resolveDataDir(requested string) (string, error) {
	if requested != "" {
		return requested, nil
	}
	for _, candidate := range []string{"data", "../data", "../../data"} {
		if _, err := os.Stat(filepath.Join(candidate, "df_Uid_data_hack.csv")); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("could not find CSV files; pass -data-dir")
}

func openCSV(path string) (*os.File, *csv.Reader, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	reader := csv.NewReader(file)
	reader.Comma = ';'
	reader.FieldsPerRecord = -1
	if _, err := reader.Read(); err != nil {
		file.Close()
		return nil, nil, fmt.Errorf("read CSV header: %w", err)
	}
	return file, reader, nil
}

func seedCompanies(ctx context.Context, pool *pgxpool.Pool, path string) (map[string]struct{}, error) {
	file, reader, err := openCSV(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	companyIDs := make(map[string]struct{}, companyLimit)
	for read := 0; read < companyLimit; read++ {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read company row: %w", err)
		}
		if len(record) == 0 || record[0] == "" {
			continue
		}
		if len(record) < 7 {
			return nil, fmt.Errorf("company CSV row %d has %d columns, expected at least 7", read+2, len(record))
		}

		revenue, _ := parseFloatAt(record, 20)
		query := `
			INSERT INTO companies (
				synthetic_u, group_id, org_type, okfs_name, company_age_gradation,
				eco_mark_label, main_okved_code, main_okved_name, revenue_company, cl_type,
				has_rko, has_guarantee, has_loan, has_leasing, has_deposit,
				has_salary_project, has_factoring, fts_flag, fts_country_name,
				negative_mark, workers_fns, workers_spark, city, region
			) VALUES (
				$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,
				$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24
			)
			ON CONFLICT (synthetic_u) DO UPDATE SET
				group_id=EXCLUDED.group_id, org_type=EXCLUDED.org_type, okfs_name=EXCLUDED.okfs_name,
				company_age_gradation=EXCLUDED.company_age_gradation, eco_mark_label=EXCLUDED.eco_mark_label,
				main_okved_code=EXCLUDED.main_okved_code, main_okved_name=EXCLUDED.main_okved_name,
				revenue_company=EXCLUDED.revenue_company, cl_type=EXCLUDED.cl_type,
				has_rko=EXCLUDED.has_rko, has_guarantee=EXCLUDED.has_guarantee,
				has_loan=EXCLUDED.has_loan, has_leasing=EXCLUDED.has_leasing,
				has_deposit=EXCLUDED.has_deposit, has_salary_project=EXCLUDED.has_salary_project,
				has_factoring=EXCLUDED.has_factoring, fts_flag=EXCLUDED.fts_flag,
				fts_country_name=EXCLUDED.fts_country_name, negative_mark=EXCLUDED.negative_mark,
				workers_fns=EXCLUDED.workers_fns, workers_spark=EXCLUDED.workers_spark,
				city=EXCLUDED.city, region=EXCLUDED.region, updated_at=now()`
		if _, err := pool.Exec(ctx, query,
			record[0], valueAt(record, 21), record[1], record[2], record[3], record[4],
			record[5], record[6], revenue, valueAt(record, 10),
			flagAt(record, 11), flagAt(record, 12), flagAt(record, 13), flagAt(record, 14), flagAt(record, 15),
			flagAt(record, 16), flagAt(record, 19), flagAt(record, 17), valueAt(record, 18),
			flagAt(record, 7), valueAt(record, 8), valueAt(record, 9), valueAt(record, 22), valueAt(record, 23),
		); err != nil {
			return nil, fmt.Errorf("upsert company %s: %w", record[0], err)
		}
		companyIDs[record[0]] = struct{}{}
	}
	return companyIDs, nil
}

func seedPersonLinks(ctx context.Context, pool *pgxpool.Pool, path string, companyIDs map[string]struct{}) (int, error) {
	file, reader, err := openCSV(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	count := 0
	for read := 0; read < linkLimit; {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return count, fmt.Errorf("read person-link row: %w", err)
		}
		read++
		if len(record) < 4 {
			continue
		}
		if _, exists := companyIDs[record[3]]; !exists {
			continue
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO company_person_links (synthetic_f, synthetic_u, city_name, rc_name)
			VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, record[0], record[3], record[1], record[2]); err != nil {
			return count, fmt.Errorf("insert person link: %w", err)
		}
		count++
	}
	return count, nil
}

func seedTransactions(ctx context.Context, pool *pgxpool.Pool, path string, companyIDs map[string]struct{}) (int, error) {
	file, reader, err := openCSV(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	count := 0
	for read := 0; read < paymentLimit; {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return count, fmt.Errorf("read transaction row: %w", err)
		}
		read++
		if len(record) < 4 {
			continue
		}
		beneficiary, payer := record[0], record[1]
		if _, exists := companyIDs[payer]; !exists {
			continue
		}
		if _, exists := companyIDs[beneficiary]; !exists {
			continue
		}
		amount, _ := strconv.ParseFloat(record[2], 64)
		transactions, _ := strconv.Atoi(record[3])
		if _, err := pool.Exec(ctx, `
			INSERT INTO b2b_transactions (payer_id, beneficiary_id, pay_amt, pay_cnt)
			VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, payer, beneficiary, amount, transactions); err != nil {
			return count, fmt.Errorf("insert transaction %s -> %s: %w", payer, beneficiary, err)
		}
		count++
	}
	return count, nil
}

func valueAt(record []string, index int) string {
	if index >= len(record) {
		return ""
	}
	return record[index]
}

func flagAt(record []string, index int) bool {
	switch valueAt(record, index) {
	case "1", "1.0", "true", "TRUE":
		return true
	default:
		return false
	}
}

func parseFloatAt(record []string, index int) (float64, error) {
	value := valueAt(record, index)
	if value == "" {
		return 0, nil
	}
	return strconv.ParseFloat(value, 64)
}
