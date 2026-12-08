// Package service: POS device pairing and on-device sign-in.
//
// Flow: an org.manage user (or a platform admin) issues a one-time pairing
// code for a terminal -> the POS posts it to /devices/pair and receives a
// device key (shown once) -> the POS sends X-Device-Key to /devices/me and
// /devices/login -> a cashier signs in with email+password or employee
// code+PIN and gets a normal tenant token pair.
package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"strconv"
	"strings"
	"time"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/devices/model"
	"golang-template-v3.2/internal/modules/devices/repository"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/cache"
	"golang-template-v3.2/internal/shared/reqctx"
	"golang-template-v3.2/internal/shared/security"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	codeTTL         = 15 * time.Minute
	codeAlphabet    = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O, 1/I
	codeLength      = 8
	pinMaxAttempts  = 5
	pinLockMinutes  = 15
	deviceCacheTime = 30 * time.Second
)

type Service struct {
	db       *database.DB
	repo     repository.Repository
	tokens   *security.TokenManager
	keys     *cache.TTL[string, *model.DeviceKeyRow] // by key prefix
	dummyPwd string
}

func New(deps modules.Deps) *Service {
	dummy, _ := security.HashPassword(uuid.NewString())
	return &Service{db: deps.DB, repo: repository.New(), tokens: deps.Tokens,
		keys: cache.NewTTL[string, *model.DeviceKeyRow](deviceCacheTime), dummyPwd: dummy}
}

// ---------------------------------------------------------- pairing codes --

// IssueCode creates a pairing code for a terminal of the caller's tenant
// (RLS + location scope decide whether the caller can see the terminal).
func (s *Service) IssueCode(ctx context.Context, terminalID uuid.UUID, _ struct{}) (*model.PairingCode, error) {
	rc := reqctx.From(ctx)
	if err := s.db.ReadTx(ctx, func(tx *gorm.DB) error { return s.repo.TerminalVisible(tx, terminalID) }); err != nil {
		return nil, err
	}
	return s.IssueCodeFor(ctx, rc.TenantID, terminalID)
}

// IssueCodeFor is the platform-console entry point (tenant given explicitly).
func (s *Service) IssueCodeFor(ctx context.Context, tenantID, terminalID uuid.UUID) (*model.PairingCode, error) {
	code, err := newCode()
	if err != nil {
		return nil, apperror.Internal(err)
	}
	rc := reqctx.From(ctx)
	var by *uuid.UUID
	if rc != nil && rc.UserID != uuid.Nil {
		by = &rc.UserID
	}
	expires := time.Now().Add(codeTTL).UTC()
	err = s.db.PlatformTenantTx(ctx, tenantID, func(tx *gorm.DB) error {
		var n int64
		if err := tx.Raw(`SELECT count(*) FROM org.terminals WHERE tenant_id = ? AND id = ? AND status <> 'retired'`,
			tenantID, terminalID).Scan(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return apperror.NotFound("terminal")
		}
		return s.repo.InsertCode(tx, tenantID, terminalID, hashCode(code), expires, by)
	})
	if err != nil {
		return nil, err
	}
	return &model.PairingCode{Code: code[:4] + "-" + code[4:], TerminalID: terminalID, ExpiresAt: expires}, nil
}

// PairingCodeFor and ForgetDeviceKey implement platformadmin/service.Devices.
func (s *Service) PairingCodeFor(ctx context.Context, tenantID, terminalID uuid.UUID) (any, error) {
	return s.IssueCodeFor(ctx, tenantID, terminalID)
}

func (s *Service) ForgetDeviceKey(prefix string) { s.keys.Delete(prefix) }

// --------------------------------------------------------------- pairing --

var errBadCode = apperror.New(400, apperror.CodeBadRequest, "pairing code is invalid, used or expired")

// Pair binds the calling device to the code's terminal and returns its key.
// A terminal has one live device: pairing revokes the previous one.
func (s *Service) Pair(ctx context.Context, in model.PairRequest) (*model.PairResult, error) {
	h := hashCode(normalizeCode(in.Code))
	var found *model.PairingRow
	if err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		var err error
		found, err = s.repo.FindCode(tx, h)
		return err
	}); err != nil {
		return nil, err
	}
	if found == nil {
		return nil, errBadCode
	}

	full, prefix, keyHash, err := security.NewAPIKey("dev")
	if err != nil {
		return nil, apperror.Internal(err)
	}
	var out model.PairResult
	err = s.db.PlatformTenantTx(ctx, found.TenantID, func(tx *gorm.DB) error {
		p, err := s.repo.FindCode(tx, h) // re-read under lock
		if err != nil {
			return err
		}
		switch {
		case p == nil || p.UsedAt != nil || time.Now().After(p.ExpiresAt):
			return errBadCode
		case p.TenantStatus != "active" && p.TenantStatus != "trial":
			return apperror.New(403, apperror.CodeTenantInactive, "tenant is "+p.TenantStatus)
		case p.TerminalStatus == "retired" || p.TerminalStatus == "suspended":
			return apperror.BusinessRule("terminal is " + p.TerminalStatus)
		}
		if out.DeviceID, err = s.repo.Pair(tx, p, in, prefix, keyHash); err != nil {
			return err
		}
		c, err := s.repo.Context(tx, p.TenantID, p.TerminalID)
		if err != nil {
			return err
		}
		out.Context = *withModules(c)
		return nil
	})
	if err != nil {
		return nil, err
	}
	out.DeviceKey = full
	return &out, nil
}

// ------------------------------------------------------- device identity --

// Device resolves X-Device-Key (cached; revocation through this API is
// immediate, revocation elsewhere within deviceCacheTime).
func (s *Service) Device(ctx context.Context, rawKey string) (*model.DeviceKeyRow, error) {
	prefix, err := security.SplitAPIKey(rawKey)
	if err != nil {
		return nil, apperror.Unauthenticated("malformed device key")
	}
	d, ok := s.keys.Get(prefix)
	if !ok {
		if err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
			d, err = s.repo.FindDeviceKey(tx, prefix)
			return err
		}); err != nil {
			return nil, err
		}
		if d == nil {
			return nil, apperror.Unauthenticated("unknown device; pair it again")
		}
		s.keys.Set(prefix, d)
	}
	if !security.APIKeyMatches(rawKey, d.KeyHash) {
		return nil, apperror.Unauthenticated("invalid device key")
	}
	if d.RevokedAt != nil {
		return nil, apperror.Unauthenticated("this device was unpaired; pair it again")
	}
	return d, nil
}

// Me returns the device's boot context and records a heartbeat.
func (s *Service) Me(ctx context.Context, d *model.DeviceKeyRow) (*model.DeviceContext, error) {
	var out *model.DeviceContext
	err := s.db.PlatformTenantTx(ctx, d.TenantID, func(tx *gorm.DB) error {
		if err := s.repo.TouchDevice(tx, d.TenantID, d.DeviceID); err != nil {
			return err
		}
		c, err := s.repo.Context(tx, d.TenantID, d.TerminalID)
		out = withModules(c)
		return err
	})
	return out, err
}

var errBadLogin = apperror.Unauthenticated("invalid credentials")

// Login signs a cashier in on the device: email+password or employee
// code+PIN. The member must be allowed at the terminal's location.
func (s *Service) Login(ctx context.Context, d *model.DeviceKeyRow, in model.DeviceLoginRequest) (*model.DeviceSession, error) {
	byEmail := in.Email != "" && in.Password != ""
	byPIN := in.EmployeeCode != "" && in.PIN != ""
	if byEmail == byPIN {
		return nil, apperror.BadRequest("send either email + password or employee_code + pin")
	}
	var dc *model.DeviceContext
	var m *model.LoginMember
	err := s.db.PlatformTenantTx(ctx, d.TenantID, func(tx *gorm.DB) error {
		var err error
		if dc, err = s.repo.Context(tx, d.TenantID, d.TerminalID); err != nil {
			return err
		}
		key := in.EmployeeCode
		if byEmail {
			key = strings.TrimSpace(in.Email)
		}
		m, err = s.repo.Member(tx, d.TenantID, dc.LocationID, byEmail, key)
		return err
	})
	if err != nil {
		return nil, err
	}

	if byEmail {
		if m == nil || m.PasswordHash == nil {
			_, _ = security.VerifyPassword(s.dummyPwd, in.Password)
			return nil, errBadLogin
		}
		if ok, err := security.VerifyPassword(*m.PasswordHash, in.Password); err != nil || !ok {
			return nil, errBadLogin
		}
	} else {
		if m == nil || m.PINHash == nil {
			_, _ = security.VerifyPassword(s.dummyPwd, in.PIN)
			return nil, errBadLogin
		}
		if m.LockedUntil != nil && time.Now().Before(*m.LockedUntil) {
			return nil, apperror.Forbidden("PIN locked after too many attempts; try again later or use your password")
		}
		ok, err := security.VerifyPassword(*m.PINHash, in.PIN)
		if err != nil || !ok {
			_ = s.db.PlatformTenantTx(ctx, d.TenantID, func(tx *gorm.DB) error {
				return s.repo.PINFailed(tx, d.TenantID, m.MembershipID, pinMaxAttempts, pinLockMinutes)
			})
			return nil, errBadLogin
		}
		_ = s.db.PlatformTenantTx(ctx, d.TenantID, func(tx *gorm.DB) error {
			return s.repo.PINOK(tx, d.TenantID, m.MembershipID)
		})
	}
	if !m.CanAccess {
		return nil, apperror.Forbidden("you are not assigned to " + dc.LocationName)
	}

	access, err := s.tokens.IssueAccess(m.UserID, d.TenantID, m.MembershipID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	refresh, err := s.tokens.IssueRefresh(m.UserID, d.TenantID, m.MembershipID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &model.DeviceSession{
		AccessToken:  model.IssuedToken(access),
		RefreshToken: model.IssuedToken(refresh),
		TenantID:     d.TenantID, MembershipID: m.MembershipID, UserID: m.UserID,
		DisplayName: m.DisplayName, TerminalID: d.TerminalID,
	}, nil
}

// ----------------------------------------------------------- offline mode --

// Roster returns the staff who may sign in at this device while it is
// offline (PIN verified locally against pin_hash). Tenant setting
// pos.offline_pin_login=false sends the roster without hashes (offline
// sign-in disabled); pos.offline_max_hours bounds how long it may be used.
func (s *Service) Roster(ctx context.Context, d *model.DeviceKeyRow) (*model.OfflineRoster, error) {
	out := &model.OfflineRoster{TerminalID: d.TerminalID, GeneratedAt: time.Now().UTC(), MaxFailedAttempts: pinMaxAttempts}
	err := s.db.PlatformTenantTx(ctx, d.TenantID, func(tx *gorm.DB) error {
		dc, err := s.repo.Context(tx, d.TenantID, d.TerminalID)
		if err != nil {
			return err
		}
		if dc.TenantStatus != "active" && dc.TenantStatus != "trial" {
			return apperror.New(403, apperror.CodeTenantInactive, "tenant is "+dc.TenantStatus)
		}
		set, err := s.repo.OfflineSettings(tx, d.TenantID)
		if err != nil {
			return err
		}
		out.LocationID = dc.LocationID
		out.OfflinePINEnabled = set.PINLogin
		out.ValidUntil = out.GeneratedAt.Add(time.Duration(set.MaxHours) * time.Hour)
		if out.Members, err = s.repo.OfflineRoster(tx, dc.LocationID); err != nil {
			return err
		}
		return s.repo.TouchDevice(tx, d.TenantID, d.DeviceID)
	})
	if err != nil {
		return nil, err
	}
	if out.Members == nil {
		out.Members = []model.OfflineMember{}
	}
	if !out.OfflinePINEnabled {
		for i := range out.Members {
			out.Members[i].PINHash = nil
		}
	}
	return out, nil
}

// Sync uploads sales rung up while offline. The device key authenticates the
// upload (the cashier's token may have expired); each sale must name its
// cashier, who must be a (non-support) member of the tenant. The batch runs
// on the RLS pool, scoped to the terminal's location; re-sending a batch_id
// returns the first result (sales.sync_batch).
func (s *Service) Sync(ctx context.Context, d *model.DeviceKeyRow, in model.DeviceSyncRequest) (*model.SyncBatch, error) {
	var loc uuid.UUID
	if err := s.db.PlatformTenantTx(ctx, d.TenantID, func(tx *gorm.DB) error {
		dc, err := s.repo.Context(tx, d.TenantID, d.TerminalID)
		if err == nil {
			loc = dc.LocationID
		}
		return err
	}); err != nil {
		return nil, err
	}

	sales := make([]map[string]any, len(in.Sales))
	var ids []uuid.UUID
	var bad []apperror.FieldError
	for i, raw := range in.Sales {
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, apperror.BadRequest("sales[" + strconv.Itoa(i) + "] is not a JSON object")
		}
		delete(m, "location_id") // the terminal decides the site
		delete(m, "terminal_id")
		str, _ := m["cashier_membership_id"].(string)
		id, err := uuid.Parse(str)
		if err != nil {
			bad = append(bad, apperror.FieldError{Field: "sales[" + strconv.Itoa(i) + "].cashier_membership_id",
				Rule: "required", Message: "each offline sale must name the cashier who signed in"})
			continue
		}
		ids = append(ids, id)
		sales[i] = m
	}
	if len(bad) > 0 {
		return nil, apperror.Validation(bad)
	}

	scope := database.Scope{TenantID: d.TenantID, LocationScope: "{" + loc.String() + "}", TerminalID: d.TerminalID.String()}
	if rc := reqctx.From(ctx); rc != nil {
		scope.RequestID, scope.ClientIP = rc.RequestID, rc.ClientIP
	}
	var out *model.SyncBatch
	err := s.db.WithScope(ctx, scope, false, func(tx *gorm.DB) error {
		valid, err := s.repo.ValidCashiers(tx, ids)
		if err != nil {
			return err
		}
		for i, id := range ids {
			if !valid[id] {
				bad = append(bad, apperror.FieldError{Field: "sales[" + strconv.Itoa(i) + "].cashier_membership_id",
					Rule: "member", Message: "not a member of this tenant"})
			}
		}
		if len(bad) > 0 {
			return apperror.Validation(bad)
		}
		body, err := json.Marshal(sales)
		if err != nil {
			return err
		}
		out, err = s.repo.SyncBatch(tx, d.TerminalID, in.BatchID, body)
		return err
	})
	return out, err
}

// ------------------------------------------------------- tenant management --

func (s *Service) Devices(ctx context.Context, terminalID uuid.UUID) ([]model.Device, error) {
	out, err := database.Read(ctx, s.db, func(tx *gorm.DB) ([]model.Device, error) {
		if err := s.repo.TerminalVisible(tx, terminalID); err != nil {
			return nil, err
		}
		return s.repo.ListDevices(tx, terminalID)
	})
	if out == nil {
		out = []model.Device{}
	}
	return out, err
}

func (s *Service) Revoke(ctx context.Context, deviceID uuid.UUID, _ struct{}) (map[string]any, error) {
	prefix, err := database.Write(ctx, s.db, func(tx *gorm.DB) (string, error) { return s.repo.RevokeDevice(tx, deviceID) })
	if err != nil {
		return nil, err
	}
	s.keys.Delete(prefix)
	return map[string]any{"id": deviceID, "revoked": true}, nil
}

// SetPIN sets a member's POS PIN (the member needs an employee code).
func (s *Service) SetPIN(ctx context.Context, membershipID uuid.UUID, in model.SetPINRequest) (map[string]any, error) {
	if weakPIN(in.PIN) {
		return nil, apperror.Validation([]apperror.FieldError{{Field: "pin", Rule: "weak", Message: "choose a less guessable PIN"}})
	}
	hash, err := security.HashPassword(in.PIN)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if _, err := database.Write(ctx, s.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, s.repo.UpsertPIN(tx, membershipID, hash)
	}); err != nil {
		return nil, err
	}
	return map[string]any{"membership_id": membershipID, "pin_set": true}, nil
}

func (s *Service) ClearPIN(ctx context.Context, membershipID uuid.UUID, _ struct{}) (map[string]any, error) {
	_, err := database.Write(ctx, s.db, func(tx *gorm.DB) (struct{}, error) { return struct{}{}, s.repo.DeletePIN(tx, membershipID) })
	return map[string]any{"membership_id": membershipID, "pin_set": false}, err
}

// ---------------------------------------------------------------- helpers --

func newCode() (string, error) {
	b := make([]byte, codeLength)
	max := big.NewInt(int64(len(codeAlphabet)))
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = codeAlphabet[n.Int64()]
	}
	return string(b), nil
}

func normalizeCode(c string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(c))
}

func hashCode(c string) string {
	sum := sha256.Sum256([]byte(c))
	return hex.EncodeToString(sum[:])
}

func weakPIN(p string) bool {
	same, asc, desc := true, true, true
	for i := 1; i < len(p); i++ {
		same = same && p[i] == p[0]
		asc = asc && p[i] == p[i-1]+1
		desc = desc && p[i] == p[i-1]-1
	}
	return same || asc || desc
}

func withModules(c *model.DeviceContext) *model.DeviceContext {
	if c == nil {
		return nil
	}
	c.Modules = []string{}
	for _, m := range strings.Split(c.ModulesCSV, ",") {
		if m != "" {
			c.Modules = append(c.Modules, m)
		}
	}
	return c
}
