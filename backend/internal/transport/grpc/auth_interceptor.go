package grpctransport

import (
	"context"
	"strings"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	teamuc "github.com/hgq287/hg-unified/backend/internal/usecase/team"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type grpcCtxKey string

const (
	ctxKeyUserID   grpcCtxKey = "grpc_user_id"
	ctxKeyUserRole grpcCtxKey = "grpc_user_role"
	ctxKeyTeamID   grpcCtxKey = "grpc_team_id"
	ctxKeyTeamRole grpcCtxKey = "grpc_team_role"
)

// UserIDFromContext returns the signed-in user ID extracted by the auth interceptor.
func UserIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyUserID).(string); ok {
		return v
	}
	return ""
}

// UserRoleFromContext returns the signed-in user's platform role extracted by the auth interceptor.
func UserRoleFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyUserRole).(string); ok && v != "" {
		return v
	}
	return domain.RoleMember
}

// TeamScopeFromContext returns the verified active TeamScope resolved from x-team-id metadata.
func TeamScopeFromContext(ctx context.Context) domain.TeamScope {
	if v, ok := ctx.Value(ctxKeyTeamID).(string); ok && v != "" {
		return domain.MustTeamScope(v)
	}
	return domain.TeamScope{}
}

// TeamRoleFromContext returns the caller's role inside the active team.
func TeamRoleFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyTeamRole).(string); ok {
		return v
	}
	return ""
}

// UnaryAuthInterceptor verifies the RS256 Bearer token, resolves x-team-id, and starts a tracing span on unary RPCs.
func UnaryAuthInterceptor(jwt *security.JWTManager, teams *teamuc.Service) grpc.UnaryServerInterceptor {
	tracer := otel.Tracer("hg-unified/grpc")
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		ctx, span := tracer.Start(ctx, info.FullMethod,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(attribute.String("rpc.method", info.FullMethod)),
		)
		defer span.End()

		claims, err := verifyMetadataToken(ctx, jwt)
		if err != nil {
			return nil, err
		}
		ctx = context.WithValue(ctx, ctxKeyUserID, claims.Subject)
		ctx = context.WithValue(ctx, ctxKeyUserRole, claims.Role)

		if teams != nil {
			active, teamErr := teams.ResolveActiveTeam(ctx, claims.Subject, readMetadataTeamID(ctx))
			if teamErr != nil {
				return nil, apperr.ToGRPC(teamErr)
			}
			ctx = context.WithValue(ctx, ctxKeyTeamID, active.Team.ID)
			ctx = context.WithValue(ctx, ctxKeyTeamRole, active.Role)
			span.SetAttributes(attribute.String("team.id", active.Team.ID))
		}
		span.SetAttributes(
			attribute.String("user.id", claims.Subject),
			attribute.String("user.role", claims.Role),
		)
		return handler(ctx, req)
	}
}

type authedServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *authedServerStream) Context() context.Context { return s.ctx }

// StreamAuthInterceptor verifies the RS256 Bearer token, resolves x-team-id, and starts a tracing span on streaming RPCs.
func StreamAuthInterceptor(jwt *security.JWTManager, teams *teamuc.Service) grpc.StreamServerInterceptor {
	tracer := otel.Tracer("hg-unified/grpc")
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		ctx, span := tracer.Start(ss.Context(), info.FullMethod,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(attribute.String("rpc.method", info.FullMethod)),
		)
		defer span.End()

		claims, err := verifyMetadataToken(ctx, jwt)
		if err != nil {
			return err
		}
		ctx = context.WithValue(ctx, ctxKeyUserID, claims.Subject)
		ctx = context.WithValue(ctx, ctxKeyUserRole, claims.Role)

		if teams != nil {
			active, teamErr := teams.ResolveActiveTeam(ctx, claims.Subject, readMetadataTeamID(ctx))
			if teamErr != nil {
				return apperr.ToGRPC(teamErr)
			}
			ctx = context.WithValue(ctx, ctxKeyTeamID, active.Team.ID)
			ctx = context.WithValue(ctx, ctxKeyTeamRole, active.Role)
			span.SetAttributes(attribute.String("team.id", active.Team.ID))
		}
		span.SetAttributes(
			attribute.String("user.id", claims.Subject),
			attribute.String("user.role", claims.Role),
		)
		wrapped := &authedServerStream{
			ServerStream: ss,
			ctx:          ctx,
		}
		return handler(srv, wrapped)
	}
}

func readMetadataTeamID(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	values := md.Get("x-team-id")
	if len(values) == 0 {
		return ""
	}
	return strings.TrimSpace(values[0])
}

func verifyMetadataToken(ctx context.Context, jwt *security.JWTManager) (*security.AccessClaims, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "Missing authorization metadata.")
	}
	values := md.Get("authorization")
	if len(values) == 0 {
		return nil, status.Error(codes.Unauthenticated, "Missing Bearer access token.")
	}
	raw := strings.TrimSpace(values[0])
	if !strings.HasPrefix(raw, "Bearer ") {
		return nil, status.Error(codes.Unauthenticated, "Authorization header must start with Bearer.")
	}
	token := strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))
	claims, err := jwt.VerifyAccessToken(token)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "Access token is invalid or expired.")
	}
	return claims, nil
}
