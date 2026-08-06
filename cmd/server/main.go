package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/xm-companies/company-service/internal/auth"
	"github.com/xm-companies/company-service/internal/config"
	"github.com/xm-companies/company-service/internal/events"
	"github.com/xm-companies/company-service/internal/handler"
	"github.com/xm-companies/company-service/internal/middleware"
	"github.com/xm-companies/company-service/internal/migrate"
	"github.com/xm-companies/company-service/internal/repository/postgres"
	"github.com/xm-companies/company-service/internal/service"
)

func main() {
	configPath := flag.String("config", "configs/config.yaml", "path to config file")
	migrationsPath := flag.String("migrations", "migrations", "path to migrations directory")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config: %v\n", err)
		os.Exit(1)
	}

	logger := newLogger(cfg.Log.Level)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := migrate.Up(cfg.Database.DSN(), *migrationsPath); err != nil {
		logger.Error("migrations failed", "error", err)
		os.Exit(1)
	}

	pool, err := postgres.NewPool(
		ctx,
		cfg.Database.DSN(),
		cfg.Database.MaxOpenConns,
		cfg.Database.MaxIdleConns,
		cfg.Database.ConnMaxLifetime,
	)
	if err != nil {
		logger.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	var producer events.Producer = events.NoopProducer{}
	if cfg.Kafka.Enabled {
		kp := events.NewKafkaProducer(cfg.Kafka.Brokers, cfg.Kafka.Topic, logger)
		producer = kp
		defer func() {
			if err := kp.Close(); err != nil {
				logger.Error("close kafka producer", "error", err)
			}
		}()
	}

	repo := postgres.NewCompanyRepository(pool)
	companySvc := service.NewCompanyService(repo, producer, logger)
	tokens := auth.NewTokenService(cfg.Auth)

	router := handler.NewRouter(handler.Deps{
		Companies: handler.NewCompanyHandler(companySvc),
		Auth:      handler.NewAuthHandler(tokens),
		Health:    handler.NewHealthHandler(pool),
		Tokens:    tokens,
		LoggerMW:  middleware.Logging(logger),
		RecoverMW: middleware.Recover(logger),
	})

	srv := &http.Server{
		Addr:         cfg.Addr(),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	go func() {
		logger.Info("server starting", "addr", cfg.Addr())
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown error", "error", err)
		os.Exit(1)
	}
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}

	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl})
	return slog.New(handler)
}
