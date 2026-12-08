// Package modules defines the contract every business module implements and
// the shared dependencies it receives. A module is a vertical slice:
//
//	modules/<name>/
//	  module.go      wiring: New(deps) builds repo -> service -> controller
//	  route.go       URL table: which handler, which middleware/permission
//	  controller/    HTTP only: bind + validate -> call service -> respond
//	  service/       business rules, transactions, authorization
//	  repository/    data access; runs the SQL in script/ on a given tx
//	  script/        SQL text (one const per statement)
//	  model/         entities (DB rows) and DTOs (request/response shapes)
//
// Dependency direction (enforced by convention + review):
//
//	controller -> service -> repository -> script
//	        \________\___________\-> model, shared/*
//
// A module may use another module only through an interface the consumer
// declares (see pricing/service.VariantFinder); it never imports another
// module's repository or script.
package modules

import (
	"log/slog"

	"golang-template-v3.2/internal/config"
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/shared/cache"
	"golang-template-v3.2/internal/shared/reqctx"
	"golang-template-v3.2/internal/shared/security"
)

// Deps are the shared infrastructure objects handed to every module.
type Deps struct {
	Config *config.Config
	Log    *slog.Logger
	DB     *database.DB
	Tokens *security.TokenManager
	// Memberships caches resolved request contexts by MembershipCacheKey.
	// Modules that change roles/scopes must invalidate it.
	Memberships *cache.TTL[string, *reqctx.RequestContext]
}

// Routers are the three groups a module can mount routes on.
// All three share the /api/v1 prefix; they differ only in the middleware
// attached to each route.
type Routers struct {
	Public Router // no auth
	User   Router // valid user token; tenant optional
	Tenant Router // tenant-bound token or API key
}

type Module interface {
	Name() string
	RegisterRoutes(r Routers)
}

// MembershipCacheKey is the cache key for one membership of one tenant.
func MembershipCacheKey(tenantID, membershipID string) string {
	return tenantID + ":" + membershipID
}
