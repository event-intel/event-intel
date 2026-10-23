package companies

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GRPCServer manages the gRPC service for company data integration with ML pipeline.
type GRPCServer struct {
	service    *Service
	grpcServer *grpc.Server
	port       int
	mu         sync.Mutex
	listener   net.Listener
}

func NewGRPCServer(service *Service, port int) *GRPCServer {
	if port <= 0 {
		port = 50051
	}
	s := &GRPCServer{
		service: service,
		port:    port,
	}
	return s
}

// Start runs the gRPC server asynchronously.
func (s *GRPCServer) Start() error {
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", s.port))
	if err != nil {
		return fmt.Errorf("failed to listen on port %d: %w", s.port, err)
	}
	s.listener = lis
	s.grpcServer = grpc.NewServer(grpc.ForceServerCodec(jsonCodec{}))

	// Register Company Service with JSON payloads encoded by jsonCodec.
	s.registerService(s.grpcServer)

	go func() {
		if err := s.grpcServer.Serve(lis); err != nil && err != grpc.ErrServerStopped {
			fmt.Printf("gRPC server error: %v\n", err)
		}
	}()

	return nil
}

func (s *GRPCServer) Stop() {
	if s.grpcServer != nil {
		s.grpcServer.GracefulStop()
	}
}

// Payload structs for wire transfer
type CompanyProfileRequest struct {
	SyntheticU string `json:"synthetic_u"`
}

type RelatedCompaniesRequest struct {
	SyntheticU        string `json:"synthetic_u"`
	MaxCounterparties int    `json:"max_counterparties"`
}

func (s *GRPCServer) registerService(srv *grpc.Server) {
	serviceDesc := grpc.ServiceDesc{
		ServiceName: "company.CompanyService",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: "GetCompanyProfile",
				Handler: func(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
					in := new(CompanyProfileRequest)
					if err := dec(in); err != nil {
						return nil, err
					}
					if in.SyntheticU == "" {
						return nil, status.Error(codes.InvalidArgument, "synthetic_u is required")
					}
					comp, err := s.service.GetCompanyProfile(ctx, in.SyntheticU)
					if err != nil {
						return nil, status.Errorf(codes.NotFound, "company %s: %v", in.SyntheticU, err)
					}
					return comp, nil
				},
			},
			{
				MethodName: "GetRelatedCompanies",
				Handler: func(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
					in := new(RelatedCompaniesRequest)
					if err := dec(in); err != nil {
						return nil, err
					}
					if in.SyntheticU == "" {
						return nil, status.Error(codes.InvalidArgument, "synthetic_u is required")
					}
					res, err := s.service.GetRelatedCompanies(ctx, in.SyntheticU, in.MaxCounterparties)
					if err != nil {
						return nil, status.Errorf(codes.Internal, "related companies %s: %v", in.SyntheticU, err)
					}
					return res, nil
				},
			},
		},
		Streams:  []grpc.StreamDesc{},
		Metadata: "docs/company.proto",
	}

	// JSON handlers retained for compatibility with the HTTP company endpoints.
	srv.RegisterService(&serviceDesc, s)
}

// Handler for HTTP REST fallback endpoint
func (s *GRPCServer) HandleGetProfileJSON(ctx context.Context, id string) ([]byte, error) {
	comp, err := s.service.GetCompanyProfile(ctx, id)
	if err != nil {
		return nil, err
	}
	return json.Marshal(comp)
}

func (s *GRPCServer) HandleGetRelatedJSON(ctx context.Context, id string, limit int) ([]byte, error) {
	res, err := s.service.GetRelatedCompanies(ctx, id, limit)
	if err != nil {
		return nil, err
	}
	return json.Marshal(res)
}
