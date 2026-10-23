package config

import (
	"os"
)

type Config struct {
	DatabaseURL     string
	HTTPAddr        string
	MLGRPCAddr      string
	CompanyGRPCAddr string
	CookieSecure    bool
}

func Load() (Config, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://postgres:postgres@localhost:5432/event_intel?sslmode=disable"
	}

	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	mlGRPCAddr := os.Getenv("ML_GRPC_ADDR")
	if mlGRPCAddr == "" {
		mlGRPCAddr = "ml:50052"
	}
	companyGRPCAddr := os.Getenv("COMPANY_GRPC_ADDR")
	if companyGRPCAddr == "" {
		companyGRPCAddr = ":50051"
	}
	cookieSecure := os.Getenv("COOKIE_SECURE") == "true"

	return Config{
		DatabaseURL:     databaseURL,
		HTTPAddr:        addr,
		MLGRPCAddr:      mlGRPCAddr,
		CompanyGRPCAddr: companyGRPCAddr,
		CookieSecure:    cookieSecure,
	}, nil
}
