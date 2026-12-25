package grpctransport

import (
	"context"
	"strings"

	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type grpcCtxKey string

const ctxKeyUserID grpcCtxKey = "grpc_user_id"

// UserIDFromContext returns the signed-in user ID extracted by the auth interceptor.
func UserIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyUserID).(string); ok {
		return v
	}
	return ""
}

// UnaryAuthInterceptor verifies the RS256 Bearer token from gRPC metadata on unary RPCs.
func UnaryAuthInterceptor(jwt *security.JWTManager) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		userID, err := verifyMetadataToken(ctx, jwt)
		if err != nil {
			return nil, err
		}
		ctx = context.WithValue(ctx, ctxKeyUserID, userID)
		return handler(ctx, req)
	}
}

type authedServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *authedServerStream) Context() context.Context { return s.ctx }

// StreamAuthInterceptor verifies the RS256 Bearer token from gRPC metadata on streaming RPCs.
func StreamAuthInterceptor(jwt *security.JWTManager) grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		userID, err := verifyMetadataToken(ss.Context(), jwt)
		if err != nil {
			return err
		}
		wrapped := &authedServerStream{
			ServerStream: ss,
			ctx:          context.WithValue(ss.Context(), ctxKeyUserID, userID),
		}
		return handler(srv, wrapped)
	}
}

func verifyMetadataToken(ctx context.Context, jwt *security.JWTManager) (string, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return "", status.Error(codes.Unauthenticated, "Missing authorization metadata.")
	}
	values := md.Get("authorization")
	if len(values) == 0 {
		return "", status.Error(codes.Unauthenticated, "Missing Bearer access token.")
	}
	raw := strings.TrimSpace(values[0])
	if !strings.HasPrefix(raw, "Bearer ") {
		return "", status.Error(codes.Unauthenticated, "Authorization header must start with Bearer.")
	}
	token := strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))
	claims, err := jwt.VerifyAccessToken(token)
	if err != nil {
		return "", status.Error(codes.Unauthenticated, "Access token is invalid or expired.")
	}
	return claims.Subject, nil
}
