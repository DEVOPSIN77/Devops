package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"

	"student-platform/metrics/auth"
	"student-platform/metrics/logger_kim"
)

func main() {
	cfg := auth.DefaultConfig()

	if v := os.Getenv("JWT_SECRET"); v != "" {
		cfg.JWTSecret = v
	}
	if v := os.Getenv("REDIS_ADDR"); v != "" {
		cfg.RedisAddr = v
	}
	if v := os.Getenv("REDIS_PASSWORD"); v != "" {
		cfg.RedisPassword = v
	}
	if v := os.Getenv("POSTGRES_HOST"); v != "" {
		cfg.PostgresDSN = "postgres://" + os.Getenv("POSTGRES_USER") + ":" +
			os.Getenv("POSTGRES_PASSWORD") + "@" + v + ":5432/" +
			os.Getenv("POSTGRES_DB") + "?sslmode=disable"
	}
	if v := os.Getenv("MAX_LOGIN_ATTEMPTS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MaxLoginAttempts = n
		}
	}
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		cfg.LogLevel = logger_kim.ParseLevel(v)
	}
	if v := os.Getenv("OPENSEARCH_URL"); v != "" {
		cfg.OpenSearchURL = v
	}
	if v := os.Getenv("OPENSEARCH_INDEX"); v != "" {
		cfg.OpenSearchIndex = v
	}

	db, err := sql.Open("postgres", cfg.PostgresDSN)
	if err != nil {
		log.Fatalf("failed to connect to postgres: %v", err)
	}
	defer db.Close()

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		log.Fatalf("failed to ping postgres: %v", err)
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	defer rdb.Close()

	rdbOk := false
	if _, err := rdb.Ping(rdb.Context()).Result(); err != nil {
		log.Printf("warning: redis not available: %v", err)
	} else {
		rdbOk = true
	}

	logConfig := logger_kim.Config{
		Level:       cfg.LogLevel,
		Format:      logger_kim.FormatJSON,
		ServiceName: "auth-service",
		Environment: getEnv("ENVIRONMENT", "production"),
		Features:    logger_kim.ProductionFeatures(),
	}

	outputs := []logger_kim.Handler{
		logger_kim.NewStdoutHandler(),
	}

	if cfg.OpenSearchURL != "" {
		osHandler, err := logger_kim.NewOpenSearchHandler(cfg.OpenSearchURL, cfg.OpenSearchIndex)
		if err != nil {
			log.Printf("warning: opensearch handler init failed: %v", err)
		} else {
			outputs = append(outputs, osHandler)
		}
	}

	logConfig.Outputs = outputs
	logger := logger_kim.New(logConfig)
	defer logger.Close()

	logger.Info("service starting",
		"postgres_connected", true,
		"redis_connected", rdbOk,
		"opensearch_configured", cfg.OpenSearchURL != "",
	)

	seeder := auth.NewSeeder(db, cfg)
	if err := seeder.Seed(); err != nil {
		logger.Warn("seed warning", "error", err)
	} else {
		logger.Info("database seed completed")
	}

	authService := auth.New(db, rdb, cfg, logger)

	ctx := context.Background()

	logger.Info("logging initial account states")
	authService.LogAllAccountsSummary(ctx)

	go func() {
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			authService.LogAllAccountsSummary(ctx)
		}
	}()

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(auth.CORSMiddleware())

	r.GET("/healthz", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	r.GET("/metrics", gin.WrapH(promhttp.Handler()))

	api := r.Group("/api")
	auth.SetupRoutes(api, authService)

	r.GET("/api/admin/metrics/dashboard", gin.WrapH(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"metrics endpoint active"}`))
	})))

	logger.Info("auth service listening", "port", 8080)
	if err := r.Run(":8080"); err != nil {
		logger.Fatal("server failed", "error", err)
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
