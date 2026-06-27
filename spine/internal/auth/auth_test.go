package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func testHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tenant, _ := TenantFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok:" + tenant))
	})
}

func do(h http.Handler, path, authz string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, nil)
	if authz != "" {
		req.Header.Set("Authorization", authz)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMiddleware_RejectsMissingAndBadKeys(t *testing.T) {
	a := NewWithKeys(map[string]string{"demo-key-1": "demo"})
	h := a.Middleware(testHandler())

	if rec := do(h, "/ingest/cricket", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("no key: got %d, want 401", rec.Code)
	}
	if rec := do(h, "/ingest/cricket", "Bearer nope"); rec.Code != http.StatusUnauthorized {
		t.Errorf("bad key: got %d, want 401", rec.Code)
	}
}

func TestMiddleware_AllowsValidKeyAndAttachesTenant(t *testing.T) {
	a := NewWithKeys(map[string]string{"demo-key-1": "demo"})
	h := a.Middleware(testHandler())

	rec := do(h, "/ingest/cricket", "Bearer demo-key-1")
	if rec.Code != http.StatusOK {
		t.Fatalf("valid key: got %d, want 200", rec.Code)
	}
	if rec.Body.String() != "ok:demo" {
		t.Errorf("tenant not attached: body=%q", rec.Body.String())
	}
}

func TestMiddleware_ExemptsHealthAndMetrics(t *testing.T) {
	a := NewWithKeys(map[string]string{"k": "t"})
	h := a.Middleware(testHandler())
	for _, p := range []string{"/healthz", "/metrics"} {
		if rec := do(h, p, ""); rec.Code != http.StatusOK {
			t.Errorf("%s should be exempt, got %d", p, rec.Code)
		}
	}
}
