package companies

import "time"

type Company struct {
	SyntheticU          string    `json:"synthetic_u"`
	Name                string    `json:"name,omitempty"`
	GroupID             string    `json:"group_id"`
	OrgType             string    `json:"org_type"`
	OkfsName            string    `json:"okfs_name"`
	CompanyAgeGradation string    `json:"company_age_gradation"`
	EcoMarkLabel        string    `json:"eco_mark_label"`
	MainOkvedCode       string    `json:"main_okved_code"`
	MainOkvedName       string    `json:"main_okved_name"`
	RevenueCompany      float64   `json:"revenue_company"`
	ClType              string    `json:"cl_type"`
	HasRKO              bool      `json:"has_rko"`
	HasGuarantee        bool      `json:"has_guarantee"`
	HasLoan             bool      `json:"has_loan"`
	HasLeasing          bool      `json:"has_leasing"`
	HasDeposit          bool      `json:"has_deposit"`
	HasSalaryProject    bool      `json:"has_salary_project"`
	HasFactoring        bool      `json:"has_factoring"`
	FtsFlag             bool      `json:"fts_flag"`
	FtsCountryName      string    `json:"fts_country_name"`
	NegativeMark        bool      `json:"negative_mark"`
	WorkersFNS          string    `json:"workers_fns"`
	WorkersSpark        string    `json:"workers_spark"`
	City                string    `json:"city"`
	Region              string    `json:"region"`
	TopCounterpartyIDs  []string  `json:"top_counterparty_ids,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type CounterpartyInfo struct {
	CompanyID         string  `json:"company_id"`
	RelationType      string  `json:"relation_type"` // "buyer", "supplier", "group", "shared_person"
	TransactionVolume float64 `json:"transaction_volume"`
	TransactionCount  int     `json:"transaction_count"`
}

type RelatedCompaniesResult struct {
	PrimaryCompanyID       string             `json:"primary_company_id"`
	GroupID                string             `json:"group_id"`
	GroupCompanyIDs        []string           `json:"group_company_ids"`
	SharedPersonCompanyIDs []string           `json:"shared_person_company_ids"`
	Counterparties         []CounterpartyInfo `json:"counterparties"`
	AllRelatedIDs          []string           `json:"all_related_ids"`
}
