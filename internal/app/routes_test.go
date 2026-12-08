package app

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang-template-v3.2/internal/config"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/shared/cache"
	"golang-template-v3.2/internal/shared/reqctx"
	"golang-template-v3.2/internal/shared/security"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

// TestMountRoutes wires every real module (no database needed: constructors
// don't query) and checks the auth layering on a few representative routes.
func TestMountRoutes(t *testing.T) {
	cfg := &config.Config{Environment: "test", EnableUtilityRoutes: true, MembershipCacheTTL: time.Second}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	deps := modules.Deps{
		Config:      cfg,
		Log:         log,
		Tokens:      security.NewTokenManager([]byte(strings.Repeat("k", 32)), "t", time.Minute, time.Hour),
		Memberships: cache.NewTTL[string, *reqctx.RequestContext](time.Second),
	}
	cfg.RequestTimeout = time.Second
	app := fiber.New() // like the template's main.go: no custom ErrorHandler
	mountRoutes(app.Group("/api/v1"), deps)

	var n int
	for _, r := range app.GetRoutes(true) {
		if strings.HasPrefix(r.Path, "/api/v1") {
			n++
			if testing.Verbose() {
				t.Logf("%-6s %s", r.Method, r.Path)
			}
		}
	}
	if n < 50 {
		t.Fatalf("expected the full route table, got %d routes", n)
	}

	cases := []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/api/v1/catalog/products", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/org/locations", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/auth/me", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/auth/login", http.StatusBadRequest}, // public: reaches validation
		{http.MethodGet, "/api/v1/does-not-exist", http.StatusNotFound},
		// platform console and devices
		{http.MethodGet, "/api/v1/platform/tenants", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/platform/auth/login", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/devices/me", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/devices/pair", http.StatusBadRequest},
		{http.MethodPost, "/api/v1/org/terminals/" + uuid.NewString() + "/pairing-code", http.StatusUnauthorized},
	}
	for _, tc := range cases {
		res, err := app.Test(httptest.NewRequest(tc.method, tc.path, nil))
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != tc.want {
			t.Errorf("%s %s: got %d want %d", tc.method, tc.path, res.StatusCode, tc.want)
		}
	}
}

// Platform tokens and tenant tokens are not interchangeable.
func TestPlatformTokenIsolation(t *testing.T) {
	cfg := &config.Config{Environment: "test", MembershipCacheTTL: time.Second, RequestTimeout: time.Second}
	tokens := security.NewTokenManager([]byte(strings.Repeat("k", 32)), "t", time.Minute, time.Hour)
	deps := modules.Deps{Config: cfg, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Tokens: tokens,
		Memberships: cache.NewTTL[string, *reqctx.RequestContext](time.Second)}
	app := fiber.New()
	mountRoutes(app.Group("/api/v1"), deps)

	platformTok, _ := tokens.IssuePlatform(uuid.New())
	accessTok, _ := tokens.IssueAccess(uuid.New(), uuid.New(), uuid.New())
	cases := []struct {
		name, path, token string
	}{
		{"platform token on a tenant route", "/api/v1/catalog/products", platformTok.Token},
		{"platform token on a user route", "/api/v1/auth/me", platformTok.Token},
		{"tenant token on the console", "/api/v1/platform/tenants", accessTok.Token},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("Authorization", "Bearer "+tc.token)
		res, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: got %d want 401", tc.name, res.StatusCode)
		}
	}
}
