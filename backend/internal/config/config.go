package config

import (
	"fmt"
	"os"
)

type Config struct {
	DatabaseURL     string
	HTTPAddr        string
	AnswerGenerator string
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
	answerGenerator := os.Getenv("ANSWER_GENERATOR")
	if answerGenerator == "" {
		answerGenerator = "stub"
	}
	if answerGenerator != "stub" {
		return Config{}, fmt.Errorf("ANSWER_GENERATOR must be stub")
	}

	return Config{
		DatabaseURL:     databaseURL,
		HTTPAddr:        addr,
		AnswerGenerator: answerGenerator,
	}, nil
}
