package grpctransport_test

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	postsv1 "github.com/hgq287/hg-unified/backend/internal/gen/postsv1"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/repository/memory"
	grpctransport "github.com/hgq287/hg-unified/backend/internal/transport/grpc"
	postuc "github.com/hgq287/hg-unified/backend/internal/usecase/post"
	teamuc "github.com/hgq287/hg-unified/backend/internal/usecase/team"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func TestPostServiceGRPC(t *testing.T) {
	store, err := memory.NewSeededStore()
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	jwt, err := security.NewEphemeralJWTManager("test-grpc", 15*time.Minute)
	if err != nil {
		t.Fatalf("jwt: %v", err)
	}
	postSvc := postuc.NewService(store.PostRepo())
	teamSvc := teamuc.NewService(store.TeamRepo(), store)

	lis := bufconn.Listen(1024 * 1024)
	srv := grpctransport.NewServer(jwt, postSvc, teamSvc)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		_ = lis.Close()
	})

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client := postsv1.NewPostServiceClient(conn)

	// Unauthenticated call must fail with Unauthenticated
	_, err = client.CreatePost(context.Background(), &postsv1.CreatePostRequest{
		Title:   "Blocked",
		Content: "No token",
	})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("expected Unauthenticated, got %v", err)
	}

	// Authenticated context
	token, _, err := jwt.SignAccessToken(memory.DemoUserID, memory.DemoUserEmail, domain.RoleMember)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	authCtx := metadata.AppendToOutgoingContext(context.Background(), "authorization", "Bearer "+token)

	// CreatePost
	created, err := client.CreatePost(authCtx, &postsv1.CreatePostRequest{
		Title:   "gRPC Post",
		Content: "Stored via shared post use case.",
	})
	if err != nil {
		t.Fatalf("CreatePost failed: %v", err)
	}
	if created.GetPost().GetAuthorId() != memory.DemoUserID {
		t.Fatalf("unexpected author id %q", created.GetPost().GetAuthorId())
	}

	// UpdatePost
	updated, err := client.UpdatePost(authCtx, &postsv1.UpdatePostRequest{
		Id:      created.GetPost().GetId(),
		Title:   "gRPC Post Updated",
		Content: "Updated cleanly.",
	})
	if err != nil || updated.GetPost().GetTitle() != "gRPC Post Updated" {
		t.Fatalf("UpdatePost failed: %v", err)
	}

	// GetPosts server-streaming
	stream, err := client.GetPosts(authCtx, &postsv1.GetPostsRequest{Limit: 10, Offset: 0})
	if err != nil {
		t.Fatalf("GetPosts failed: %v", err)
	}
	count := 0
	for {
		item, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("stream recv: %v", err)
		}
		if item.GetPost().GetId() == "aaaa3333-3333-4333-8333-333333333333" {
			t.Fatal("expected unpublished draft post to be excluded from gRPC GetPosts")
		}
		if item.GetPost().GetId() != "" {
			count++
		}
	}
	if count != 4 {
		t.Fatalf("expected 4 streamed published posts (3 seeded published + 1 created), got %d", count)
	}
}
