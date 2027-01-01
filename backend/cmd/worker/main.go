package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/config"
	"github.com/hgq287/hg-unified/backend/internal/platform/logger"
	"github.com/hgq287/hg-unified/backend/internal/platform/mailer"
	"github.com/hgq287/hg-unified/backend/internal/platform/postgres"
	"github.com/hgq287/hg-unified/backend/internal/platform/telemetry"
	pgrepo "github.com/hgq287/hg-unified/backend/internal/repository/postgres"
	"github.com/hgq287/hg-unified/backend/internal/worker"
)

func main() {
	cfg, err := config.LoadWorker()
	if err != nil {
		panic(err)
	}

	log := logger.New(cfg.LogLevel, cfg.AppEnv)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTracing, err := telemetry.InitTracing(ctx, cfg.OTELEnabled, cfg.OTELServiceName, cfg.OTELExporterOTLPEndpoint)
	if err != nil {
		log.Error("failed to initialize worker tracing", "error", err)
		os.Exit(1)
	}

	metrics := telemetry.NewMetrics()

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("failed to connect to postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if cfg.AutoMigrate {
		if err := postgres.MigrateUp(ctx, pool); err != nil {
			log.Error("failed to run migrations", "error", err)
			os.Exit(1)
		}
	}

	jobRepo := pgrepo.NewJobRepository(pool)
	tokenRepo := pgrepo.NewRefreshTokenRepository(pool)
	authTokenRepo := pgrepo.NewAuthTokenRepository(pool)
	oauthRepo := pgrepo.NewOAuthRepository(pool)

	var mailSender mailer.Mailer
	if cfg.SMTPHost != "" {
		mailSender = mailer.NewSMTPMailer(mailer.SMTPConfig{
			Host:     cfg.SMTPHost,
			Port:     cfg.SMTPPort,
			Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword,
			From:     cfg.SMTPFrom,
		})
		log.Info("worker using SMTP mailer", "host", cfg.SMTPHost, "port", cfg.SMTPPort)
	} else {
		mailSender = mailer.NewLogMailer(log)
		log.Info("worker using log mailer (set SMTP_HOST to send real emails)")
	}

	runner := worker.NewRunner(jobRepo, worker.Options{
		Concurrency:     cfg.WorkerConcurrency,
		PollInterval:    cfg.WorkerPollInterval,
		BaseBackoff:     5 * time.Second,
		CleanupInterval: time.Hour,
		Logger:          log,
		Metrics:         metrics,
	})
	worker.RegisterDefaultHandlers(runner, worker.HandlerDeps{
		Logger:     log,
		Mailer:     mailSender,
		WebURL:     cfg.AppWebURL,
		Tokens:     tokenRepo,
		AuthTokens: authTokenRepo,
		OAuth:      oauthRepo,
	})

	log.Info("background worker started",
		"concurrency", cfg.WorkerConcurrency,
		"poll_interval", cfg.WorkerPollInterval.String(),
	)

	runner.Start(ctx)

	log.Info("background worker stopped cleanly")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := shutdownTracing(shutdownCtx); err != nil {
		log.Error("tracing shutdown error", "error", err)
	}
}
