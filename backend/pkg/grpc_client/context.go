package grpcclient

import "context"

// The getters below return the request metadata stored by WithClientIP,
// WithUserAgent and WithUserID, or an empty string.

func ClientIPFromContext(ctx context.Context) string  { return contextValue(ctx, clientIPKey) }
func UserAgentFromContext(ctx context.Context) string { return contextValue(ctx, userAgentKey) }
func UserIDFromContext(ctx context.Context) string    { return contextValue(ctx, userIDKey) }

func contextValue(ctx context.Context, key ctxKey) string {
	value, _ := ctx.Value(key).(string)
	return value
}
