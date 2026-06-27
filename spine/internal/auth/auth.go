// Package auth provides API-key authentication for the tenant-facing HTTP
// surfaces (push ingestion, and optionally delivery) — part of the multi-tenant
// hosted API (P3-1). Keys map to tenants; the keys come from the streams
// registry. Auth is opt-in (off by default for the laptop demo).
package auth

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Authenticator validates bearer API keys and resolves them to a tenant.
type Authenticator struct {
	keys map[string]string // api_key -> tenant
}

// NewWithKeys builds an Authenticator from an explicit key→tenant map (tests).
func NewWithKeys(keys map[string]string) *Authenticator {
	return &Authenticator{keys: keys}
}

// Tenant returns the tenant for a key and whether it is valid.
func (a *Authenticator) Tenant(key string) (string, bool) {
	t, ok := a.keys[key]
	return t, ok
}

type ctxKey struct{}

// TenantFromContext returns the authenticated tenant set by Middleware.
func TenantFromContext(ctx context.Context) (string, bool) {
	t, ok := ctx.Value(ctxKey{}).(string)
	return t, ok
}

// Middleware enforces a valid `Authorization: Bearer <key>` header, attaching
// the resolved tenant to the request context. Health/metrics paths are exempt.
func (a *Authenticator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}
		key := bearer(r.Header.Get("Authorization"))
		tenant, ok := a.Tenant(key)
		if !ok {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, tenant)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearer(header string) string {
	const p = "Bearer "
	if strings.HasPrefix(header, p) {
		return strings.TrimSpace(header[len(p):])
	}
	return ""
}

// LoadKeysFromDSN reads distinct (api_key, tenant) pairs from the streams table.
func LoadKeysFromDSN(ctx context.Context, dsn string) (*Authenticator, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("auth: connect: %w", err)
	}
	defer pool.Close()

	rows, err := pool.Query(ctx,
		"SELECT api_key, tenant FROM streams WHERE api_key IS NOT NULL AND api_key <> ''")
	if err != nil {
		return nil, fmt.Errorf("auth: query keys: %w", err)
	}
	defer rows.Close()

	keys := map[string]string{}
	for rows.Next() {
		var key, tenant string
		if err := rows.Scan(&key, &tenant); err != nil {
			return nil, err
		}
		keys[key] = tenant
	}
	return &Authenticator{keys: keys}, rows.Err()
}
