package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/config"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/postgres"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/repository/memory"
	pgrepo "github.com/hgq287/hg-unified/backend/internal/repository/postgres"
	teamuc "github.com/hgq287/hg-unified/backend/internal/usecase/team"
)

func main() {
	if err := config.LoadDotEnv(".env", "backend/.env"); err != nil {
		fmt.Fprintf(os.Stderr, "load .env: %v\n", err)
		os.Exit(1)
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "production") {
		fmt.Fprintln(os.Stderr, "Refusing to seed demo accounts when APP_ENV=production. Use cmd/createadmin instead.")
		os.Exit(1)
	}
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		os.Exit(1)
	}
	clientSecret := strings.TrimSpace(os.Getenv("SEED_OAUTH_CLIENT_SECRET"))
	if clientSecret == "" {
		clientSecret = memory.DemoClientSecret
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

	userRepo := pgrepo.NewUserRepository(pool)
	teamRepo := pgrepo.NewTeamRepository(pool)
	postRepo := pgrepo.NewPostRepository(pool)
	oauthRepo := pgrepo.NewOAuthRepository(pool)
	teamSvc := teamuc.NewService(teamRepo, userRepo)

	now := time.Now().UTC()
	adminHash, err := security.HashPassword(memory.AdminUserPassword)
	if err != nil {
		panic(err)
	}
	demoHash, err := security.HashPassword(memory.DemoUserPassword)
	if err != nil {
		panic(err)
	}

	seedUsers := []domain.User{
		{
			ID:           memory.AdminUserID,
			Email:        memory.AdminUserEmail,
			Name:         "Admin User",
			Role:         domain.RoleAdmin,
			PasswordHash: adminHash,
			CreatedAt:    now,
			UpdatedAt:    now,
		},
		{
			ID:           memory.DemoUserID,
			Email:        memory.DemoUserEmail,
			Name:         "Demo User",
			Role:         domain.RoleMember,
			PasswordHash: demoHash,
			CreatedAt:    now,
			UpdatedAt:    now,
		},
	}

	for _, u := range seedUsers {
		if _, err := userRepo.Create(ctx, u); err != nil {
			if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindConflict {
				fmt.Fprintf(os.Stderr, "seed user %s: %v\n", u.Email, err)
				os.Exit(1)
			}
		}
		if _, err := teamSvc.EnsurePersonalTeam(ctx, u); err != nil {
			fmt.Fprintf(os.Stderr, "ensure personal team for %s: %v\n", u.Email, err)
			os.Exit(1)
		}
	}

	// Ensure shared Demo Workspace with admin as owner and demo user as member.
	if _, err := teamRepo.FindByID(ctx, memory.DemoSharedTeamID); err != nil {
		_, err = teamRepo.Create(ctx, domain.Team{
			ID:         memory.DemoSharedTeamID,
			Name:       "Demo Workspace",
			Slug:       "demo-workspace",
			IsPersonal: false,
			CreatedBy:  memory.AdminUserID,
			CreatedAt:  now,
			UpdatedAt:  now,
		}, domain.TeamMember{
			TeamID:    memory.DemoSharedTeamID,
			UserID:    memory.AdminUserID,
			Role:      domain.TeamRoleOwner,
			CreatedAt: now,
			UpdatedAt: now,
		})
		if err != nil {
			if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindConflict {
				fmt.Fprintf(os.Stderr, "seed shared team: %v\n", err)
				os.Exit(1)
			}
		}
	}
	_ = teamRepo.AddMember(ctx, domain.TeamMember{
		TeamID:    memory.DemoSharedTeamID,
		UserID:    memory.DemoUserID,
		Role:      domain.TeamRoleMember,
		CreatedAt: now,
		UpdatedAt: now,
	})

	clientHash, err := security.HashPassword(clientSecret)
	if err != nil {
		panic(err)
	}
	if err := oauthRepo.UpsertClient(ctx, domain.OAuthClient{
		ID:               "cccc1111-1111-4111-8111-111111111111",
		ClientID:         memory.DemoClientID,
		ClientSecretHash: clientHash,
		Name:             "hg-unified Web Demo",
		RedirectURIs:     []string{memory.DemoRedirectURI},
		Grants:           []string{"password", "authorization_code", "refresh_token"},
		CreatedAt:        now,
		UpdatedAt:        now,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "seed oauth client: %v\n", err)
		os.Exit(1)
	}

	existingPosts, total, err := postRepo.ListPublic(ctx, domain.PostFilter{Limit: 1, Offset: 0})
	if err != nil {
		fmt.Fprintf(os.Stderr, "check posts: %v\n", err)
		os.Exit(1)
	}
	if total == 0 && len(existingPosts) == 0 {
		scope := domain.MustTeamScope(memory.DemoSharedTeamID)
		_, err = postRepo.Create(ctx, scope, domain.Post{
			ID:        "aaaa1111-1111-4111-8111-111111111111",
			TeamID:    memory.DemoSharedTeamID,
			Title:     "Welcome to hg-unified",
			Content:   "Your Postgres database is seeded and ready.",
			Published: true,
			AuthorID:  memory.DemoUserID,
			CreatedAt: now,
			UpdatedAt: now,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "seed post: %v\n", err)
			os.Exit(1)
		}
	}

	fmt.Println("Seed complete.")
	fmt.Printf("  Admin user:   %s / %s (role: admin)\n", memory.AdminUserEmail, memory.AdminUserPassword)
	fmt.Printf("  Member user:  %s / %s (role: member)\n", memory.DemoUserEmail, memory.DemoUserPassword)
	fmt.Printf("  Shared team:  Demo Workspace (%s)\n", memory.DemoSharedTeamID)
	fmt.Printf("  OAuth client: %s\n", memory.DemoClientID)
}
