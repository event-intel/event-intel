package config

import (
	"fmt"
	"os"
)

type Config struct {
	DatabaseURL     string
	HTTPAddr        string
	MLGRPCAddr      string
	CompanyGRPCAddr string
}

func Load() (Config, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	mlGRPCAddr := os.Getenv("ML_GRPC_ADDR")
	if mlGRPCAddr == "" {
		return Config{}, fmt.Errorf("ML_GRPC_ADDR is required")
	}
	companyGRPCAddr := os.Getenv("COMPANY_GRPC_ADDR")
	if companyGRPCAddr == "" {
		companyGRPCAddr = ":50052"
	}

	return Config{
		DatabaseURL:     databaseURL,
		HTTPAddr:        addr,
		MLGRPCAddr:      mlGRPCAddr,
		CompanyGRPCAddr: companyGRPCAddr,
	}, nil
}
