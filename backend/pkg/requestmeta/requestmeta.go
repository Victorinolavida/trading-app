// Package requestmeta carries details of the HTTP request to the modules, which
// use them in their logs.
package requestmeta

import "context"

type ctxKey string

const (
	clientIPKey  ctxKey = "client_ip"
	userAgentKey ctxKey = "user_agent"
	userIDKey    ctxKey = "user_id"
)

func WithClientIP(ctx context.Context, ip string) context.Context {
	return with(ctx, clientIPKey, ip)
}

func WithUserAgent(ctx context.Context, userAgent string) context.Context {
	return with(ctx, userAgentKey, userAgent)
}

func WithUserID(ctx context.Context, id string) context.Context {
	return with(ctx, userIDKey, id)
}

func ClientIP(ctx context.Context) string  { return get(ctx, clientIPKey) }
func UserAgent(ctx context.Context) string { return get(ctx, userAgentKey) }
func UserID(ctx context.Context) string    { return get(ctx, userIDKey) }

func with(ctx context.Context, key ctxKey, value string) context.Context {
	if value == "" {
		return ctx
	}
	return context.WithValue(ctx, key, value)
}

func get(ctx context.Context, key ctxKey) string {
	value, _ := ctx.Value(key).(string)
	return value
}
