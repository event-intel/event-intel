package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	DatabaseURL     string
	HTTPAddr        string
	CookieSecure    bool
	AnswerGenerator string
}

func Load() (Config, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	secure := os.Getenv("COOKIE_SECURE")
	production := os.Getenv("APP_ENV") == "production"
	cookieSecure := production
	if secure != "" {
		var err error
		cookieSecure, err = strconv.ParseBool(secure)
		if err != nil {
			return Config{}, fmt.Errorf("COOKIE_SECURE must be true or false: %w", err)
		}
		if production && !cookieSecure {
			return Config{}, fmt.Errorf("COOKIE_SECURE cannot be false in production")
		}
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
		DatabaseURL: databaseURL, HTTPAddr: addr, CookieSecure: cookieSecure,
		AnswerGenerator: answerGenerator,
	}, nil
}
