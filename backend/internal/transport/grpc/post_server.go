package grpctransport

import (
	"context"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	postsv1 "github.com/hgq287/hg-unified/backend/internal/gen/postsv1"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	postuc "github.com/hgq287/hg-unified/backend/internal/usecase/post"
	teamuc "github.com/hgq287/hg-unified/backend/internal/usecase/team"
	"google.golang.org/grpc"
)

// PostServer implements posts.PostService on top of the shared post use case.
type PostServer struct {
	postsv1.UnimplementedPostServiceServer
	posts *postuc.Service
}

// NewServer creates a gRPC server with auth + team interceptors and PostService registered.
func NewServer(jwt *security.JWTManager, posts *postuc.Service, teams *teamuc.Service) *grpc.Server {
	srv := grpc.NewServer(
		grpc.UnaryInterceptor(UnaryAuthInterceptor(jwt, teams)),
		grpc.StreamInterceptor(StreamAuthInterceptor(jwt, teams)),
	)
	postsv1.RegisterPostServiceServer(srv, &PostServer{posts: posts})
	return srv
}

func (s *PostServer) CreatePost(ctx context.Context, req *postsv1.CreatePostRequest) (*postsv1.CreatePostResponse, error) {
	created, err := s.posts.Create(ctx, TeamScopeFromContext(ctx), UserIDFromContext(ctx), postuc.CreateInput{
		Title:     req.GetTitle(),
		Content:   req.GetContent(),
		Published: true,
	})
	if err != nil {
		return nil, apperr.ToGRPC(err)
	}
	return &postsv1.CreatePostResponse{Post: toProtoPost(created)}, nil
}

func (s *PostServer) UpdatePost(ctx context.Context, req *postsv1.UpdatePostRequest) (*postsv1.UpdatePostResponse, error) {
	title := req.GetTitle()
	content := req.GetContent()
	updated, err := s.posts.Update(
		ctx,
		TeamScopeFromContext(ctx),
		req.GetId(),
		UserIDFromContext(ctx),
		UserRoleFromContext(ctx),
		TeamRoleFromContext(ctx),
		postuc.UpdateInput{
			Title:   &title,
			Content: &content,
		},
	)
	if err != nil {
		return nil, apperr.ToGRPC(err)
	}
	return &postsv1.UpdatePostResponse{Post: toProtoPost(updated)}, nil
}

func (s *PostServer) GetPosts(req *postsv1.GetPostsRequest, stream grpc.ServerStreamingServer[postsv1.GetPostsResponse]) error {
	posts, _, err := s.posts.List(stream.Context(), domain.PostFilter{
		Limit:  int(req.GetLimit()),
		Offset: int(req.GetOffset()),
	})
	if err != nil {
		return apperr.ToGRPC(err)
	}
	for _, p := range posts {
		if err := stream.Send(&postsv1.GetPostsResponse{Post: toProtoPost(p)}); err != nil {
			return err
		}
	}
	return nil
}

func toProtoPost(p domain.Post) *postsv1.Post {
	return &postsv1.Post{
		Id:        p.ID,
		Title:     p.Title,
		Content:   p.Content,
		AuthorId:  p.AuthorID,
		CreatedAt: p.CreatedAt.Unix(),
		UpdatedAt: p.UpdatedAt.Unix(),
	}
}
