package middleware_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/reqctx"
	"golang-template-v3.2/internal/shared/response"
	"golang-template-v3.2/internal/shared/security"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

// fakeResolver stands in for the auth service (no database needed).
type fakeResolver struct {
	perms   []string
	modules []string
	apiKey  string
}

func (f fakeResolver) ResolveMembership(_ context.Context, tenantID, userID, membershipID uuid.UUID) (*reqctx.RequestContext, error) {
	rc := &reqctx.RequestContext{TenantID: tenantID, UserID: userID, MembershipID: membershipID,
		LocationScope: "*", Permissions: map[string]struct{}{}, Modules: map[string]struct{}{}}
	for _, p := range f.perms {
		rc.Permissions[p] = struct{}{}
	}
	for _, m := range f.modules {
		rc.Modules[m] = struct{}{}
	}
	return rc, nil
}

func (f fakeResolver) ResolveAPIKey(_ context.Context, raw string) (*reqctx.RequestContext, error) {
	if raw != f.apiKey {
		return nil, apperror.Unauthenticated("invalid API key")
	}
	return &reqctx.RequestContext{TenantID: uuid.New(), LocationScope: "{}",
		Permissions: map[string]struct{}{"catalog.view": {}}}, nil
}

func newApp(t *testing.T, r fakeResolver) (*fiber.App, *security.TokenManager) {
	t.Helper()
	tm := security.NewTokenManager([]byte(strings.Repeat("s", 32)), "test", time.Minute, time.Hour)
	app := fiber.New(fiber.Config{ErrorHandler: func(c fiber.Ctx, err error) error {
		var ae *apperror.Error
		if !errors.As(err, &ae) {
			ae = apperror.Internal(err)
		}
		return response.Error(c, ae)
	}})
	app.Use(middleware.RequestContext(5 * time.Second))

	api := app.Group("/api/v1")
	auth := middleware.Authenticate(tm, r)
	routers := modules.Routers{
		Public: modules.NewRouter(api),
		User:   modules.NewRouter(api, auth),
		Tenant: modules.NewRouter(api, auth, middleware.RequireTenant()),
	}
	ok := func(c fiber.Ctx) error {
		rc := middleware.RC(c)
		return response.OK(c, fiber.Map{"principal": rc.Principal, "tenant": rc.TenantID})
	}
	routers.Public.Group("/auth").Post("/login", ok)
	routers.User.Group("/auth").Get("/me", ok)
	g := routers.Tenant.Group("/catalog")
	g.Get("/products", ok)
	g.With(middleware.RequirePermission("catalog.manage")).Post("/products", ok)
	g.With(middleware.RequireModule("lot_tracking")).Get("/lots", ok)
	return app, tm
}

func do(t *testing.T, app *fiber.App, method, path string, hdr map[string]string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.NewDecoder(res.Body).Decode(&body)
	return res.StatusCode, body
}

func bearer(tok string) map[string]string { return map[string]string{"Authorization": "Bearer " + tok} }

func TestPublicRouteSkipsAuth(t *testing.T) {
	app, _ := newApp(t, fakeResolver{})
	if code, _ := do(t, app, http.MethodPost, "/api/v1/auth/login", nil); code != http.StatusOK {
		t.Fatalf("public route: got %d", code)
	}
}

func TestTenantRouteNeedsToken(t *testing.T) {
	app, _ := newApp(t, fakeResolver{})
	code, body := do(t, app, http.MethodGet, "/api/v1/catalog/products", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("got %d", code)
	}
	if e, _ := body["error"].(map[string]any); e["code"] != string(apperror.CodeUnauthenticated) {
		t.Fatalf("unexpected body %v", body)
	}
}

func TestUserTokenCannotReachTenantRoutes(t *testing.T) {
	app, tm := newApp(t, fakeResolver{})
	tok, _ := tm.IssueUser(uuid.New())
	if code, _ := do(t, app, http.MethodGet, "/api/v1/auth/me", bearer(tok.Token)); code != http.StatusOK {
		t.Fatalf("/auth/me with user token: %d", code)
	}
	if code, _ := do(t, app, http.MethodGet, "/api/v1/catalog/products", bearer(tok.Token)); code != http.StatusUnauthorized {
		t.Fatalf("tenant route with user token: %d", code)
	}
}

func TestRefreshTokenRejectedAsBearer(t *testing.T) {
	app, tm := newApp(t, fakeResolver{})
	tok, _ := tm.IssueRefresh(uuid.New(), uuid.New(), uuid.New())
	if code, _ := do(t, app, http.MethodGet, "/api/v1/auth/me", bearer(tok.Token)); code != http.StatusUnauthorized {
		t.Fatalf("refresh token as bearer: %d", code)
	}
}

func TestPermissionAndModuleGates(t *testing.T) {
	app, tm := newApp(t, fakeResolver{perms: []string{"catalog.view"}})
	tok, _ := tm.IssueAccess(uuid.New(), uuid.New(), uuid.New())
	h := bearer(tok.Token)

	if code, _ := do(t, app, http.MethodGet, "/api/v1/catalog/products", h); code != http.StatusOK {
		t.Fatalf("read: %d", code)
	}
	if code, _ := do(t, app, http.MethodPost, "/api/v1/catalog/products", h); code != http.StatusForbidden {
		t.Fatalf("write without catalog.manage: %d", code)
	}
	code, body := do(t, app, http.MethodGet, "/api/v1/catalog/lots", h)
	if e, _ := body["error"].(map[string]any); code != http.StatusForbidden || e["code"] != string(apperror.CodeFeatureDisabled) {
		t.Fatalf("module gate: %d %v", code, body)
	}

	app2, tm2 := newApp(t, fakeResolver{perms: []string{"catalog.manage"}, modules: []string{"lot_tracking"}})
	tok2, _ := tm2.IssueAccess(uuid.New(), uuid.New(), uuid.New())
	if code, _ := do(t, app2, http.MethodPost, "/api/v1/catalog/products", bearer(tok2.Token)); code != http.StatusOK {
		t.Fatalf("write with catalog.manage: %d", code)
	}
	if code, _ := do(t, app2, http.MethodGet, "/api/v1/catalog/lots", bearer(tok2.Token)); code != http.StatusOK {
		t.Fatalf("module enabled: %d", code)
	}
}

func TestAPIKey(t *testing.T) {
	app, _ := newApp(t, fakeResolver{apiKey: "pk_test_x.secret"})
	code, body := do(t, app, http.MethodGet, "/api/v1/catalog/products", map[string]string{middleware.APIKeyHeader: "pk_test_x.secret"})
	if code != http.StatusOK {
		t.Fatalf("api key: %d", code)
	}
	if data, _ := body["response"].(map[string]any); data["principal"] != string(reqctx.PrincipalAPIClient) {
		t.Fatalf("principal: %v", body)
	}
	if code, _ := do(t, app, http.MethodGet, "/api/v1/catalog/products", map[string]string{middleware.APIKeyHeader: "nope"}); code != http.StatusUnauthorized {
		t.Fatalf("bad api key: %d", code)
	}
}
