package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hgq287/hg-unified/backend/internal/config"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/postgres"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/platform/validation"
	pgrepo "github.com/hgq287/hg-unified/backend/internal/repository/postgres"
	teamuc "github.com/hgq287/hg-unified/backend/internal/usecase/team"
)

func main() {
	if err := config.LoadDotEnv(".env", "backend/.env"); err != nil {
		fmt.Fprintf(os.Stderr, "load .env: %v\n", err)
		os.Exit(1)
	}

	emailFlag := flag.String("email", strings.TrimSpace(os.Getenv("ADMIN_EMAIL")), "Admin email address")
	nameFlag := flag.String("name", strings.TrimSpace(os.Getenv("ADMIN_NAME")), "Admin display name")
	promoteFlag := flag.Bool("promote", false, "Promote an existing account with this email to admin")
	flag.Parse()

	email := validation.NormalizeEmail(*emailFlag)
	if !validation.IsValidEmail(email) {
		fmt.Fprintln(os.Stderr, "A valid --email (or ADMIN_EMAIL) is required.")
		os.Exit(1)
	}
	name := strings.TrimSpace(*nameFlag)
	if name == "" {
		name = "Admin"
	}
	if len(name) < 2 || len(name) > 100 {
		fmt.Fprintln(os.Stderr, "Name must be between 2 and 100 characters.")
		os.Exit(1)
	}

	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required.")
		os.Exit(1)
	}

	password := os.Getenv("ADMIN_PASSWORD")
	if !*promoteFlag && strings.TrimSpace(password) == "" {
		fmt.Fprint(os.Stderr, "Enter admin password (at least 8 characters): ")
		reader := bufio.NewReader(os.Stdin)
		line, err := reader.ReadString('\n')
		if err != nil && len(line) == 0 {
			fmt.Fprintf(os.Stderr, "read password: %v\n", err)
			os.Exit(1)
		}
		password = strings.TrimRight(line, "\r\n")
	}
	if !*promoteFlag && len(password) < 8 {
		fmt.Fprintln(os.Stderr, "Password must be at least 8 characters long. Set ADMIN_PASSWORD or enter it when prompted.")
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

	if !strings.EqualFold(strings.TrimSpace(os.Getenv("AUTO_MIGRATE")), "false") {
		if err := postgres.MigrateUp(ctx, pool); err != nil {
			fmt.Fprintf(os.Stderr, "run migrations: %v\n", err)
			os.Exit(1)
		}
	}

	userRepo := pgrepo.NewUserRepository(pool)
	now := time.Now().UTC()

	if *promoteFlag {
		existing, err := userRepo.FindByEmail(ctx, email)
		if err != nil {
			fmt.Fprintf(os.Stderr, "find user %s: %v\n", email, err)
			os.Exit(1)
		}
		updated, err := userRepo.UpdateRole(ctx, existing.ID, domain.RoleAdmin, now)
		if err != nil {
			fmt.Fprintf(os.Stderr, "promote user %s: %v\n", email, err)
			os.Exit(1)
		}
		fmt.Printf("Promoted %s (%s) to admin.\n", updated.Email, updated.ID)
		return
	}

	hash, err := security.HashPassword(password)
	if err != nil {
		fmt.Fprintf(os.Stderr, "hash password: %v\n", err)
		os.Exit(1)
	}

	created, err := userRepo.Create(ctx, domain.User{
		ID:           uuid.NewString(),
		Email:        email,
		Name:         name,
		Role:         domain.RoleAdmin,
		PasswordHash: hash,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		if appErr, ok := apperr.As(err); ok && appErr.Kind == apperr.KindConflict {
			fmt.Fprintf(os.Stderr, "User %s already exists. Pass --promote to grant admin role.\n", email)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "create admin: %v\n", err)
		os.Exit(1)
	}

	teamSvc := teamuc.NewService(pgrepo.NewTeamRepository(pool), userRepo)
	if _, err := teamSvc.EnsurePersonalTeam(ctx, created); err != nil {
		fmt.Fprintf(os.Stderr, "create personal team for admin: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Created admin user %s (%s).\n", created.Email, created.ID)
}
