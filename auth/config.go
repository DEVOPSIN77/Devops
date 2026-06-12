package auth

import (
	"time"

	"student-platform/metrics/logger_kim"
)

type Config struct {
	JWTSecret        string
	AccessTokenTTL   time.Duration
	RefreshTokenTTL  time.Duration
	MaxLoginAttempts int
	LockoutDuration  time.Duration
	MaxActiveSessions int
	BcryptCost       int
	RedisAddr        string
	RedisPassword    string
	RedisDB          int
	PostgresDSN      string
	LogLevel         logger_kim.Level
	OpenSearchURL    string
	OpenSearchIndex  string
}

func DefaultConfig() Config {
	return Config{
		JWTSecret:         "change-me-in-production",
		AccessTokenTTL:    15 * time.Minute,
		RefreshTokenTTL:   7 * 24 * time.Hour,
		MaxLoginAttempts:  5,
		LockoutDuration:   15 * time.Minute,
		MaxActiveSessions: 2,
		BcryptCost:        12,
		RedisAddr:         "localhost:6379",
		RedisPassword:     "",
		RedisDB:           0,
		PostgresDSN:       "postgres://postgres:postgres@localhost:5432/student_platform?sslmode=disable",
		LogLevel:          logger_kim.LevelInfo,
		OpenSearchIndex:   "logs-auth",
	}
}
