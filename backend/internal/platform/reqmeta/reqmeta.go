package reqmeta

import "context"

// Metadata carries per-request identifiers down to use cases for audit logs and sessions.
type Metadata struct {
	RequestID string
	IPAddress string
	UserAgent string
}

type ctxKey struct{}

// WithMetadata attaches request metadata to ctx.
func WithMetadata(ctx context.Context, meta Metadata) context.Context {
	return context.WithValue(ctx, ctxKey{}, meta)
}

// FromContext returns the request metadata stored in ctx, or zero Metadata if absent.
func FromContext(ctx context.Context) Metadata {
	if v, ok := ctx.Value(ctxKey{}).(Metadata); ok {
		return v
	}
	return Metadata{}
}

// RequestID returns the request ID stored in ctx.
func RequestID(ctx context.Context) string {
	return FromContext(ctx).RequestID
}

// IPAddress returns the caller IP address stored in ctx.
func IPAddress(ctx context.Context) string {
	return FromContext(ctx).IPAddress
}

// UserAgent returns the caller User-Agent stored in ctx.
func UserAgent(ctx context.Context) string {
	return FromContext(ctx).UserAgent
}
