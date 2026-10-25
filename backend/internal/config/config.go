package config

import (
	"os"
)

type Config struct {
	DatabaseURL     string
	HTTPAddr        string
	MLGRPCAddr      string
	MLHTTPAddr      string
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
	// HTTP-адрес ML для SSE-стриминга чата. Пустое значение отключает
	// стриминг (чат работает по синхронному gRPC-контракту).
	mlHTTPAddr := os.Getenv("ML_HTTP_ADDR")
	if mlHTTPAddr == "" {
		mlHTTPAddr = "http://ml:8000"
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
		MLHTTPAddr:      mlHTTPAddr,
		CompanyGRPCAddr: companyGRPCAddr,
		CookieSecure:    cookieSecure,
	}, nil
}
