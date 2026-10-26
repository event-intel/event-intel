package companies

import (
	"context"
  "errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AccessChecker interface {
	HasAccess(context.Context, uuid.UUID, string) (bool, error)
}

type PostgresAccessChecker struct {
	pool *pgxpool.Pool
}

func NewPostgresAccessChecker(pool *pgxpool.Pool) *PostgresAccessChecker {
	return &PostgresAccessChecker{pool: pool}
}

func (c *PostgresAccessChecker) HasAccess(ctx context.Context, userID uuid.UUID, companyID string) (bool, error) {
	var allowed bool
	err := c.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM company_memberships
			WHERE user_id = $1 AND company_id = $2
		)`, userID, companyID).Scan(&allowed)
	return allowed, err
}

type UserCompanyRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	OrgType   string `json:"org_type,omitempty"`
	City      string `json:"city,omitempty"`
	OkvedName string `json:"okved_name,omitempty"`
}

type Repository interface {
	GetByID(ctx context.Context, id string) (*Company, error)
	GetRelatedCompanies(ctx context.Context, id string, maxCounterparties int) (*RelatedCompaniesResult, error)
	UpsertCompany(ctx context.Context, c *Company) error
	CreateCompany(ctx context.Context, userID uuid.UUID, c *Company) error
	ListUserCompanies(ctx context.Context, userID uuid.UUID) ([]UserCompanyRecord, error)
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) GetByID(ctx context.Context, id string) (*Company, error) {
	query := `
	SELECT
		synthetic_u, COALESCE(name, ''), group_id, org_type, okfs_name,
		company_age_gradation, eco_mark_label, main_okved_code,
		main_okved_name, revenue_company, cl_type,
		has_rko, has_guarantee, has_loan, has_leasing,
		has_deposit, has_salary_project, has_factoring,
		fts_flag, fts_country_name, negative_mark,
		workers_fns, workers_spark, city, region,
		created_at, updated_at
	FROM companies
	WHERE synthetic_u = $1;
	`
	var c Company
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&c.SyntheticU, &c.Name, &c.GroupID, &c.OrgType, &c.OkfsName,
		&c.CompanyAgeGradation, &c.EcoMarkLabel, &c.MainOkvedCode,
		&c.MainOkvedName, &c.RevenueCompany, &c.ClType,
		&c.HasRKO, &c.HasGuarantee, &c.HasLoan, &c.HasLeasing,
		&c.HasDeposit, &c.HasSalaryProject, &c.HasFactoring,
		&c.FtsFlag, &c.FtsCountryName, &c.NegativeMark,
		&c.WorkersFNS, &c.WorkersSpark, &c.City, &c.Region,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("company not found: %s", id)
		}
		return nil, fmt.Errorf("query company: %w", err)
	}

	// Fetch top counterparties
	counterpartiesQuery := `
	SELECT DISTINCT beneficiary_id FROM b2b_transactions WHERE payer_id = $1
	UNION
	SELECT DISTINCT payer_id FROM b2b_transactions WHERE beneficiary_id = $1
	LIMIT 10;
	`
	rows, err := r.pool.Query(ctx, counterpartiesQuery, id)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var cpID string
			if err := rows.Scan(&cpID); err == nil && cpID != id {
				c.TopCounterpartyIDs = append(c.TopCounterpartyIDs, cpID)
			}
		}
	}

	return &c, nil
}

func (r *PostgresRepository) GetRelatedCompanies(ctx context.Context, id string, maxCounterparties int) (*RelatedCompaniesResult, error) {
	comp, err := r.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	res := &RelatedCompaniesResult{
		PrimaryCompanyID: id,
		GroupID:          comp.GroupID,
	}
	allRelatedSet := make(map[string]struct{})

	// 1. Group members (holding companies)
	if comp.GroupID != "" {
		groupQuery := `
		SELECT synthetic_u FROM companies 
		WHERE group_id = $1 AND synthetic_u != $2 
		LIMIT 20;
		`
		gRows, err := r.pool.Query(ctx, groupQuery, comp.GroupID, id)
		if err == nil {
			defer gRows.Close()
			for gRows.Next() {
				var gID string
				if err := gRows.Scan(&gID); err == nil {
					res.GroupCompanyIDs = append(res.GroupCompanyIDs, gID)
					allRelatedSet[gID] = struct{}{}
				}
			}
		}
	}

	// 2. Shared Person links (physical person connects companies)
	personQuery := `
	SELECT DISTINCT cpl2.synthetic_u 
	FROM company_person_links cpl1
	JOIN company_person_links cpl2 ON cpl1.synthetic_f = cpl2.synthetic_f
	WHERE cpl1.synthetic_u = $1 AND cpl2.synthetic_u != $1
	LIMIT 20;
	`
	pRows, err := r.pool.Query(ctx, personQuery, id)
	if err == nil {
		defer pRows.Close()
		for pRows.Next() {
			var pID string
			if err := pRows.Scan(&pID); err == nil {
				res.SharedPersonCompanyIDs = append(res.SharedPersonCompanyIDs, pID)
				allRelatedSet[pID] = struct{}{}
			}
		}
	}

	// 3. B2B Counterparties by payment volume
	if maxCounterparties <= 0 {
		maxCounterparties = 15
	}
	txQuery := `
	SELECT 
		CASE WHEN payer_id = $1 THEN beneficiary_id ELSE payer_id END AS partner_id,
		CASE WHEN payer_id = $1 THEN 'supplier' ELSE 'buyer' END AS relation,
		pay_amt, pay_cnt
	FROM b2b_transactions
	WHERE payer_id = $1 OR beneficiary_id = $1
	ORDER BY pay_amt DESC
	LIMIT $2;
	`
	txRows, err := r.pool.Query(ctx, txQuery, id, maxCounterparties)
	if err == nil {
		defer txRows.Close()
		for txRows.Next() {
			var cp CounterpartyInfo
			if err := txRows.Scan(&cp.CompanyID, &cp.RelationType, &cp.TransactionVolume, &cp.TransactionCount); err == nil {
				res.Counterparties = append(res.Counterparties, cp)
				allRelatedSet[cp.CompanyID] = struct{}{}
			}
		}
	}

	for relID := range allRelatedSet {
		res.AllRelatedIDs = append(res.AllRelatedIDs, relID)
	}

	return res, nil
}

func (r *PostgresRepository) UpsertCompany(ctx context.Context, c *Company) error {
	query := `
	INSERT INTO companies (
		synthetic_u, group_id, org_type, okfs_name,
		company_age_gradation, eco_mark_label, main_okved_code,
		main_okved_name, revenue_company, cl_type,
		has_rko, has_guarantee, has_loan, has_leasing,
		has_deposit, has_salary_project, has_factoring,
		fts_flag, fts_country_name, negative_mark,
		workers_fns, workers_spark, city, region
	)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24)
	ON CONFLICT (synthetic_u) DO UPDATE SET
		group_id = EXCLUDED.group_id,
		revenue_company = EXCLUDED.revenue_company,
		main_okved_code = EXCLUDED.main_okved_code,
		main_okved_name = EXCLUDED.main_okved_name,
		has_loan = EXCLUDED.has_loan,
		has_deposit = EXCLUDED.has_deposit,
		has_factoring = EXCLUDED.has_factoring,
		fts_flag = EXCLUDED.fts_flag,
		fts_country_name = EXCLUDED.fts_country_name,
		updated_at = now();
	`
	_, err := r.pool.Exec(ctx, query,
		c.SyntheticU, c.GroupID, c.OrgType, c.OkfsName,
		c.CompanyAgeGradation, c.EcoMarkLabel, c.MainOkvedCode,
		c.MainOkvedName, c.RevenueCompany, c.ClType,
		c.HasRKO, c.HasGuarantee, c.HasLoan, c.HasLeasing,
		c.HasDeposit, c.HasSalaryProject, c.HasFactoring,
		c.FtsFlag, c.FtsCountryName, c.NegativeMark,
		c.WorkersFNS, c.WorkersSpark, c.City, c.Region,
	)
	return err
}

func (r *PostgresRepository) CreateCompany(ctx context.Context, userID uuid.UUID, c *Company) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	companyQuery := `
	INSERT INTO companies (
		synthetic_u, name, group_id, org_type, okfs_name,
		company_age_gradation, eco_mark_label, main_okved_code,
		main_okved_name, revenue_company, cl_type,
		has_rko, has_guarantee, has_loan, has_leasing,
		has_deposit, has_salary_project, has_factoring,
		fts_flag, fts_country_name, negative_mark,
		workers_fns, workers_spark, city, region,
		created_at, updated_at
	) VALUES (
		$1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
		$11, $12, $13, $14, $15, $16, $17, $18, $19, $20,
		$21, $22, $23, $24, $25, now(), now()
	)
	ON CONFLICT (synthetic_u) DO UPDATE SET
		name = EXCLUDED.name,
		org_type = EXCLUDED.org_type,
		main_okved_code = EXCLUDED.main_okved_code,
		main_okved_name = EXCLUDED.main_okved_name,
		city = EXCLUDED.city,
		region = EXCLUDED.region,
		updated_at = now();
	`
	_, err = tx.Exec(ctx, companyQuery,
		c.SyntheticU, c.Name, c.GroupID, c.OrgType, c.OkfsName,
		c.CompanyAgeGradation, c.EcoMarkLabel, c.MainOkvedCode,
		c.MainOkvedName, c.RevenueCompany, c.ClType,
		c.HasRKO, c.HasGuarantee, c.HasLoan, c.HasLeasing,
		c.HasDeposit, c.HasSalaryProject, c.HasFactoring,
		c.FtsFlag, c.FtsCountryName, c.NegativeMark,
		c.WorkersFNS, c.WorkersSpark, c.City, c.Region,
	)
	if err != nil {
		return fmt.Errorf("insert company: %w", err)
	}

	membershipQuery := `
	INSERT INTO company_memberships (user_id, company_id, created_at)
	VALUES ($1, $2, now())
	ON CONFLICT (user_id, company_id) DO NOTHING;
	`
	_, err = tx.Exec(ctx, membershipQuery, userID, c.SyntheticU)
	if err != nil {
		return fmt.Errorf("insert membership: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *PostgresRepository) ListUserCompanies(ctx context.Context, userID uuid.UUID) ([]UserCompanyRecord, error) {
	query := `
	SELECT c.synthetic_u, COALESCE(c.name, ''), COALESCE(c.org_type, ''), COALESCE(c.city, ''), COALESCE(c.main_okved_name, '')
	FROM companies c
	JOIN company_memberships m ON c.synthetic_u = m.company_id
	WHERE m.user_id = $1
	ORDER BY c.created_at ASC;
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("query user companies: %w", err)
	}
	defer rows.Close()

	var res []UserCompanyRecord
	for rows.Next() {
		var rec UserCompanyRecord
		if err := rows.Scan(&rec.ID, &rec.Name, &rec.OrgType, &rec.City, &rec.OkvedName); err != nil {
			return nil, fmt.Errorf("scan user company: %w", err)
		}
		res = append(res, rec)
	}
	if res == nil {
		res = []UserCompanyRecord{}
	}
	return res, nil
}
