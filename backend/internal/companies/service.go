package companies

import (
	"context"
	"fmt"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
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
