package companies

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"

	companypb "github.com/event-intel/event-intel/backend/internal/companies/pb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type CompanyGRPCServer struct {
	companypb.UnimplementedCompanyServiceServer
	pool       *pgxpool.Pool
	address    string
	grpcServer *grpc.Server
	listener   net.Listener
}

func NewCompanyGRPCServer(pool *pgxpool.Pool, address string) *CompanyGRPCServer {
	return &CompanyGRPCServer{pool: pool, address: address, grpcServer: grpc.NewServer()}
}

func NewGRPCServer(service *Service, port int) *CompanyGRPCServer {
	addr := fmt.Sprintf(":%d", port)
	if port <= 0 {
		addr = ":50051"
	}
	var pool *pgxpool.Pool
	if pr, ok := service.repo.(*PostgresRepository); ok {
		pool = pr.pool
	}
	return NewCompanyGRPCServer(pool, addr)
}

func (s *CompanyGRPCServer) Start() error {
	listener, err := net.Listen("tcp", s.address)
	if err != nil {
		return fmt.Errorf("listen for company gRPC: %w", err)
	}
	s.listener = listener
	companypb.RegisterCompanyServiceServer(s.grpcServer, s)
	go func() {
		if err := s.grpcServer.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			fmt.Printf("company gRPC server failed: %v\n", err)
		}
	}()
	return nil
}

func (s *CompanyGRPCServer) Stop() {
	if s.grpcServer != nil {
		s.grpcServer.GracefulStop()
	}
}

func (s *CompanyGRPCServer) GetCompanyProfile(ctx context.Context, request *companypb.CompanyProfileRequest) (*companypb.CompanyProfileResponse, error) {
	if request.GetSyntheticU() == "" {
		return nil, status.Error(codes.InvalidArgument, "synthetic_u is required")
	}
	var profile companypb.CompanyProfileResponse
	err := s.pool.QueryRow(ctx, `
		SELECT synthetic_u, COALESCE(group_id,''), COALESCE(org_type,''), COALESCE(okfs_name,''),
		       COALESCE(company_age_gradation,''), COALESCE(eco_mark_label,''),
		       COALESCE(main_okved_code,''), COALESCE(main_okved_name,''), COALESCE(revenue_company,0),
		       COALESCE(cl_type,''), COALESCE(has_rko,false), COALESCE(has_guarantee,false),
		       COALESCE(has_loan,false), COALESCE(has_leasing,false), COALESCE(has_deposit,false),
		       COALESCE(has_salary_project,false), COALESCE(has_factoring,false), COALESCE(fts_flag,false),
		       COALESCE(fts_country_name,''), COALESCE(negative_mark,false), COALESCE(workers_fns,''),
		       COALESCE(workers_spark,''), COALESCE(city,''), COALESCE(region,'')
		FROM companies WHERE synthetic_u = $1`, request.SyntheticU,
	).Scan(
		&profile.SyntheticU, &profile.GroupId, &profile.OrgType, &profile.OkfsName,
		&profile.CompanyAgeGradation, &profile.EcoMarkLabel, &profile.MainOkvedCode,
		&profile.MainOkvedName, &profile.RevenueCompany, &profile.ClType, &profile.HasRko,
		&profile.HasGuarantee, &profile.HasLoan, &profile.HasLeasing, &profile.HasDeposit,
		&profile.HasSalaryProject, &profile.HasFactoring, &profile.FtsFlag, &profile.FtsCountryName,
		&profile.NegativeMark, &profile.WorkersFns, &profile.WorkersSpark, &profile.City, &profile.Region,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Errorf(codes.NotFound, "company %s not found", request.SyntheticU)
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load company profile: %v", err)
	}
	profile.TopCounterpartyIds, err = s.topCounterparties(ctx, request.SyntheticU)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load top counterparties: %v", err)
	}
	return &profile, nil
}

func (s *CompanyGRPCServer) GetRelatedCompanies(ctx context.Context, request *companypb.RelatedCompaniesRequest) (*companypb.RelatedCompaniesResponse, error) {
	if request.GetSyntheticU() == "" {
		return nil, status.Error(codes.InvalidArgument, "synthetic_u is required")
	}
	profile, err := s.GetCompanyProfile(ctx, &companypb.CompanyProfileRequest{SyntheticU: request.SyntheticU})
	if err != nil {
		return nil, err
	}
	result := &companypb.RelatedCompaniesResponse{PrimaryCompanyId: request.SyntheticU, GroupId: profile.GroupId}
	allRelated := make(map[string]struct{})

	if profile.GroupId != "" {
		rows, err := s.pool.Query(ctx, `SELECT synthetic_u FROM companies WHERE group_id = $1 AND synthetic_u <> $2 ORDER BY synthetic_u LIMIT 20`, profile.GroupId, request.SyntheticU)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "load group companies: %v", err)
		}
		for rows.Next() {
			var companyID string
			if err := rows.Scan(&companyID); err != nil {
				rows.Close()
				return nil, status.Errorf(codes.Internal, "scan group company: %v", err)
			}
			result.GroupCompanyIds = append(result.GroupCompanyIds, companyID)
			allRelated[companyID] = struct{}{}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, status.Errorf(codes.Internal, "read group companies: %v", err)
		}
		rows.Close()
	}

	personRows, err := s.pool.Query(ctx, `
		SELECT DISTINCT other.synthetic_u
		FROM company_person_links current
		JOIN company_person_links other ON other.synthetic_f = current.synthetic_f
		WHERE current.synthetic_u = $1 AND other.synthetic_u <> $1
		ORDER BY other.synthetic_u LIMIT 20`, request.SyntheticU)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load shared-person companies: %v", err)
	}
	for personRows.Next() {
		var companyID string
		if err := personRows.Scan(&companyID); err != nil {
			personRows.Close()
			return nil, status.Errorf(codes.Internal, "scan shared-person company: %v", err)
		}
		result.SharedPersonCompanyIds = append(result.SharedPersonCompanyIds, companyID)
		allRelated[companyID] = struct{}{}
	}
	if err := personRows.Err(); err != nil {
		personRows.Close()
		return nil, status.Errorf(codes.Internal, "read shared-person companies: %v", err)
	}
	personRows.Close()

	limit := request.MaxCounterparties
	if limit <= 0 {
		limit = 15
	}
	rows, err := s.pool.Query(ctx, `
		SELECT CASE WHEN payer_id = $1 THEN beneficiary_id ELSE payer_id END,
		       CASE WHEN payer_id = $1 THEN 'supplier' ELSE 'buyer' END,
		       pay_amt, pay_cnt
		FROM b2b_transactions WHERE payer_id = $1 OR beneficiary_id = $1
		ORDER BY pay_amt DESC LIMIT $2`, request.SyntheticU, limit)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load counterparties: %v", err)
	}
	for rows.Next() {
		counterparty := &companypb.CounterpartyInfo{}
		if err := rows.Scan(&counterparty.CompanyId, &counterparty.RelationType, &counterparty.TransactionVolume, &counterparty.TransactionCount); err != nil {
			rows.Close()
			return nil, status.Errorf(codes.Internal, "scan counterparty: %v", err)
		}
		result.Counterparties = append(result.Counterparties, counterparty)
		allRelated[counterparty.CompanyId] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, status.Errorf(codes.Internal, "read counterparties: %v", err)
	}
	rows.Close()

	for companyID := range allRelated {
		result.AllRelatedIds = append(result.AllRelatedIds, companyID)
	}
	sort.Strings(result.AllRelatedIds)
	return result, nil
}

func (s *CompanyGRPCServer) topCounterparties(ctx context.Context, companyID string) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT partner_id FROM (
			SELECT CASE WHEN payer_id = $1 THEN beneficiary_id ELSE payer_id END AS partner_id,
			       MAX(pay_amt) AS volume
			FROM b2b_transactions WHERE payer_id = $1 OR beneficiary_id = $1
			GROUP BY partner_id
		) partners ORDER BY volume DESC, partner_id LIMIT 10`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0, 10)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}