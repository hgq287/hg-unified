package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/config"
	"github.com/hgq287/hg-unified/backend/internal/platform/postgres"
)

func main() {
	if err := config.LoadDotEnv(".env", "backend/.env"); err != nil {
		fmt.Fprintf(os.Stderr, "load .env: %v\n", err)
		os.Exit(1)
	}
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := postgres.Connect(ctx, dbURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect postgres: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := postgres.MigrateUp(ctx, pool); err != nil {
		fmt.Fprintf(os.Stderr, "run migrations: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Migrations are up to date.")
}
