package reqmeta

import "context"

// Metadata holds request-scoped info (request ID and client IP) for logging and audit records.
type Metadata struct {
	RequestID string
	IPAddress string
}

type ctxKey struct{}

// WithMetadata attaches request metadata to ctx.
func WithMetadata(ctx context.Context, meta Metadata) context.Context {
	return context.WithValue(ctx, ctxKey{}, meta)
}

// FromContext returns the request metadata stored in ctx, or an empty Metadata value.
func FromContext(ctx context.Context) Metadata {
	if v, ok := ctx.Value(ctxKey{}).(Metadata); ok {
		return v
	}
	return Metadata{}
}

// RequestID returns the request ID from ctx, or an empty string.
func RequestID(ctx context.Context) string {
	return FromContext(ctx).RequestID
}

// IPAddress returns the client IP address from ctx, or an empty string.
func IPAddress(ctx context.Context) string {
	return FromContext(ctx).IPAddress
}
