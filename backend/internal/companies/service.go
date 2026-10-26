package companies

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

type CreateCompanyRequest struct {
	Type       string   `json:"type"`
	Name       string   `json:"name"`
	Industries []string `json:"industries"`
	Country    string   `json:"country"`
	City       string   `json:"city"`
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func InferOKVED(industries []string) (code string, name string) {
	joined := strings.ToLower(strings.Join(industries, " "))
	switch {
	case strings.Contains(joined, "компьют") || strings.Contains(joined, "it") || strings.Contains(joined, "информацион") || strings.Contains(joined, "софт") || strings.Contains(joined, "по"):
		return "46.51", "Торговля оптовая компьютерами, периферийными устройствами к компьютерам и программным обеспечением"
	case strings.Contains(joined, "перевоз") || strings.Contains(joined, "логист") || strings.Contains(joined, "транспорт") || strings.Contains(joined, "доставк"):
		return "52.29", "Деятельность вспомогательная прочая, связанная с перевозками"
	case strings.Contains(joined, "строит") || strings.Contains(joined, "ремонт") || strings.Contains(joined, "монтаж"):
		return "41.20", "Строительство жилых и нежилых зданий"
	case strings.Contains(joined, "металл") || strings.Contains(joined, "сталь") || strings.Contains(joined, "производств"):
		return "25.11", "Производство строительных металлических конструкций, изделий и их частей"
	case strings.Contains(joined, "фарм") || strings.Contains(joined, "медицин") || strings.Contains(joined, "аптек"):
		return "46.46", "Торговля оптовая фармацевтической продукцией"
	case strings.Contains(joined, "недвижим") || strings.Contains(joined, "аренд"):
		return "68.20", "Аренда и управление собственным или арендованным недвижимым имуществом"
	case strings.Contains(joined, "гостиниц") || strings.Contains(joined, "отел") || strings.Contains(joined, "туризм") || strings.Contains(joined, "ресторан") || strings.Contains(joined, "общепит"):
		return "55.10", "Деятельность гостиниц и прочих мест для временного проживания"
	case strings.Contains(joined, "банк") || strings.Contains(joined, "финанс") || strings.Contains(joined, "инвест") || strings.Contains(joined, "страхов"):
		return "64.19", "Денежное посредничество прочее"
	case strings.Contains(joined, "розниц") || strings.Contains(joined, "магазин"):
		return "47.19", "Торговля розничная прочая в неспециализированных магазинах"
	default:
		return "46.90", "Торговля оптовая неспециализированная"
	}
}

func (s *Service) CreateCompany(ctx context.Context, userID uuid.UUID, req CreateCompanyRequest) (*Company, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("company name cannot be empty")
	}
	orgType := strings.TrimSpace(req.Type)
	if orgType == "" {
		orgType = "ООО"
	}
	city := strings.TrimSpace(req.City)
	if city == "" {
		city = "Москва"
	}
	region := city
	if strings.TrimSpace(req.Country) != "" && !strings.Contains(strings.ToLower(req.Country), "росси") {
		region = fmt.Sprintf("%s, %s", req.Country, city)
	}

	okvedCode, okvedName := InferOKVED(req.Industries)

	idSuffix := strings.ToUpper(strings.ReplaceAll(uuid.New().String(), "-", "")[:8])
	syntheticU := fmt.Sprintf("U_%s", idSuffix)

	comp := &Company{
		SyntheticU:          syntheticU,
		Name:                name,
		OrgType:             orgType,
		OkfsName:            "Частная собственность",
		CompanyAgeGradation: "от 3 до 5 лет",
		EcoMarkLabel:        "Стабильный",
		MainOkvedCode:       okvedCode,
		MainOkvedName:       okvedName,
		RevenueCompany:      150000000.0,
		ClType:              "corporate",
		HasRKO:              true,
		HasGuarantee:        false,
		HasLoan:             true,
		HasLeasing:          false,
		HasDeposit:          false,
		HasSalaryProject:    true,
		HasFactoring:        false,
		FtsFlag:             false,
		NegativeMark:        false,
		WorkersFNS:          "15-50",
		WorkersSpark:        "20-40",
		City:                city,
		Region:              region,
	}

	if err := s.repo.CreateCompany(ctx, userID, comp); err != nil {
		return nil, fmt.Errorf("create company in repository: %w", err)
	}

	return comp, nil
}

func (s *Service) ListUserCompanies(ctx context.Context, userID uuid.UUID) ([]UserCompanyRecord, error) {
	return s.repo.ListUserCompanies(ctx, userID)
}

func (s *Service) GetCompanyProfile(ctx context.Context, id string) (*Company, error) {
	if id == "" {
		return nil, fmt.Errorf("company id cannot be empty")
	}
	return s.repo.GetByID(ctx, id)
}

func (s *Service) GetRelatedCompanies(ctx context.Context, id string, limit int) (*RelatedCompaniesResult, error) {
	if id == "" {
		return nil, fmt.Errorf("company id cannot be empty")
	}
	return s.repo.GetRelatedCompanies(ctx, id, limit)
}
