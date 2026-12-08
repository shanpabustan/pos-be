package repository

import (
	"encoding/json"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/platformadmin/model"
	"golang-template-v3.2/internal/modules/platformadmin/script"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository struct{}

func New() Repository { return Repository{} }

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ------------------------------------------------------------------ admins --

func (Repository) AdminCredential(tx *gorm.DB, email string) (*model.AdminCredential, error) {
	var rows []model.AdminCredential
	if err := tx.Raw(script.AdminCredential, email).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (Repository) ActiveRole(tx *gorm.DB, userID uuid.UUID) (string, error) {
	var roles []string
	err := tx.Raw(script.ActiveAdminRole, userID).Scan(&roles).Error
	if err != nil || len(roles) == 0 {
		return "", err
	}
	return roles[0], nil
}

func (Repository) GetAdmin(tx *gorm.DB, userID uuid.UUID) (*model.Admin, error) {
	var a model.Admin
	return &a, database.ScanOne(tx.Raw(script.GetAdmin, userID), &a, "platform admin")
}

func (Repository) ListAdmins(tx *gorm.DB) ([]model.Admin, error) {
	var out []model.Admin
	return out, tx.Raw(script.ListAdmins).Scan(&out).Error
}

func (Repository) TouchLogin(tx *gorm.DB, userID uuid.UUID) error {
	return tx.Exec(script.TouchLogin, userID).Error
}

func (Repository) FindUser(tx *gorm.DB, email string) (*uuid.UUID, error) {
	var rows []database.IDRow
	if err := tx.Raw(script.FindUserByEmail, email).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0].ID, nil
}

func (Repository) InsertUser(tx *gorm.DB, email, name string, passwordHash *string) (uuid.UUID, error) {
	return database.ScanID(tx.Raw(script.InsertUser, email, name, passwordHash), "user")
}

func (Repository) InsertAdmin(tx *gorm.DB, userID uuid.UUID, role string) error {
	return tx.Exec(script.InsertAdmin, userID, role).Error
}

func (Repository) UpdateAdmin(tx *gorm.DB, userID uuid.UUID, in model.UpdateAdminRequest) (*model.Admin, error) {
	var a model.Admin
	var row database.IDRow
	err := database.UpdateVersioned(tx, &row, "platform admin", script.UpdateAdmin,
		[]any{in.Role, in.Status, userID, in.Version}, script.AdminExists, userID)
	if err != nil {
		return nil, err
	}
	return &a, database.ScanOne(tx.Raw(script.GetAdmin, userID), &a, "platform admin")
}

func (Repository) OtherActiveSuperAdmins(tx *gorm.DB, userID uuid.UUID) (int64, error) {
	var n int64
	return n, tx.Raw(script.CountActiveSuperAdmins, userID).Scan(&n).Error
}

// ----------------------------------------------------------------- tenants --

func (Repository) ListTenants(tx *gorm.DB, f model.TenantFilter, p pagination.Params) ([]model.Tenant, error) {
	var out []model.Tenant
	st, q := nullStr(f.Status), nullStr(f.Q)
	return out, tx.Raw(script.ListTenants, st, st, q, q, q, p.FetchLimit(), p.Offset()).Scan(&out).Error
}

func (Repository) GetTenant(tx *gorm.DB, id uuid.UUID) (*model.Tenant, error) {
	var t model.Tenant
	return &t, database.ScanOne(tx.Raw(script.GetTenant, id), &t, "tenant")
}

func (Repository) Features(tx *gorm.DB, tenantID uuid.UUID) ([]model.Feature, error) {
	var out []model.Feature
	return out, tx.Raw(script.TenantFeatures, tenantID).Scan(&out).Error
}

func (Repository) Owners(tx *gorm.DB, tenantID uuid.UUID) ([]model.Member, error) {
	var out []model.Member
	return out, tx.Raw(script.TenantOwners, tenantID).Scan(&out).Error
}

func (Repository) Provision(tx *gorm.DB, payload map[string]any) (*model.ProvisionResult, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	var raw string
	if err := tx.Raw(script.Provision, string(b)).Row().Scan(&raw); err != nil {
		return nil, err
	}
	var out model.ProvisionResult
	return &out, json.Unmarshal([]byte(raw), &out)
}

func (Repository) UpdateTenant(tx *gorm.DB, id uuid.UUID, in model.UpdateTenantRequest) error {
	var t database.IDRow
	status := ""
	if in.Status != nil {
		status = *in.Status
	}
	return database.UpdateVersioned(tx, &t, "tenant", script.UpdateTenant,
		[]any{in.Name, in.Status, status, status, in.DefaultTimezone, in.DefaultLocale, status, id, in.Version},
		script.TenantExists, id)
}

type ModuleInfo struct {
	Code      string           `gorm:"column:code"`
	IsCore    bool             `gorm:"column:is_core"`
	DependsOn pgtype.TextArray `gorm:"column:depends_on"`
}

func (Repository) Modules(tx *gorm.DB) ([]ModuleInfo, error) {
	var out []ModuleInfo
	return out, tx.Raw(script.ModuleInfo).Scan(&out).Error
}

func (Repository) EnabledModules(tx *gorm.DB, tenantID uuid.UUID) ([]string, error) {
	var out []string
	return out, tx.Raw(script.EnabledModules, tenantID).Scan(&out).Error
}

func (Repository) UpsertFeature(tx *gorm.DB, tenantID uuid.UUID, code string, enabled bool) error {
	return tx.Exec(script.UpsertFeature, tenantID, code, enabled).Error
}

func (Repository) MembershipIDs(tx *gorm.DB, tenantID uuid.UUID) ([]uuid.UUID, error) {
	var rows []database.IDRow
	if err := tx.Raw(script.TenantMembershipIDs, tenantID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out, nil
}

// ------------------------------------------------------------------- plans --

func (Repository) ListPlans(tx *gorm.DB) ([]model.Plan, error) {
	var out []model.Plan
	return out, tx.Raw(script.ListPlans).Scan(&out).Error
}

func (Repository) InsertPlan(tx *gorm.DB, in model.CreatePlanRequest) (uuid.UUID, error) {
	limits, _ := json.Marshal(in.Limits)
	if in.Limits == nil {
		limits = []byte("{}")
	}
	return database.ScanID(tx.Raw(script.InsertPlan, in.Code, in.Name, string(limits), pgtype.TextArray(in.IncludedModules),
		in.Price, in.CurrencyCode, in.BillingPeriod, in.TrialDays, in.GraceDays, in.Description), "plan")
}

func (Repository) PlanByCode(tx *gorm.DB, code string) (*model.Plan, error) {
	var p model.Plan
	return &p, database.ScanOne(tx.Raw(script.PlanByCode, code), &p, "plan")
}

// ChangePlan runs platform.change_plan (closes the live subscription, opens
// one on the new plan, carries add-ons and overrides, logs the event).
func (Repository) ChangePlan(tx *gorm.DB, tenantID uuid.UUID, planCode string, status, end, actor any) error {
	_, err := database.ScanID(tx.Raw(script.ChangePlan, tenantID, planCode, status, end, actor), "subscription")
	return err
}

// -------------------------------------------------------- support sessions --

func (Repository) OpenSupport(tx *gorm.DB, tenantID, adminID uuid.UUID, reason string, minutes int) (*model.SupportSession, error) {
	id, err := database.ScanID(tx.Raw(script.OpenSupport, tenantID, adminID, reason, minutes), "support session")
	if err != nil {
		return nil, err
	}
	return Repository{}.GetSupport(tx, id)
}

func (Repository) EndSupport(tx *gorm.DB, id uuid.UUID) (*model.SupportSession, error) {
	if _, err := database.ScanID(tx.Raw(script.EndSupport, id), "support session"); err != nil {
		return nil, err
	}
	return Repository{}.GetSupport(tx, id)
}

func (Repository) GetSupport(tx *gorm.DB, id uuid.UUID) (*model.SupportSession, error) {
	var s model.SupportSession
	return &s, database.ScanOne(tx.Raw(script.GetSupport, id), &s, "support session")
}

func (Repository) ListSupport(tx *gorm.DB, f model.SupportSessionFilter, p pagination.Params) ([]model.SupportSession, error) {
	var out []model.SupportSession
	return out, tx.Raw(script.ListSupport, f.TenantID, f.TenantID, f.ActiveOnly, p.FetchLimit(), p.Offset()).Scan(&out).Error
}

// --------------------------------------------------------------- terminals --

func (Repository) Terminals(tx *gorm.DB, tenantID uuid.UUID) ([]model.TerminalRow, error) {
	var out []model.TerminalRow
	return out, tx.Raw(script.ListTerminals, tenantID).Scan(&out).Error
}

func (Repository) RevokeDevice(tx *gorm.DB, adminID, tenantID, deviceID uuid.UUID) (string, error) {
	var rows []struct {
		KeyPrefix string `gorm:"column:key_prefix"`
	}
	if err := tx.Raw(script.RevokeDevice, adminID, tenantID, deviceID).Scan(&rows).Error; err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", gorm.ErrRecordNotFound
	}
	return rows[0].KeyPrefix, nil
}

// ------------------------------------------------------------------- audit --

func (Repository) Audit(tx *gorm.DB, adminID uuid.UUID, action string, tenantID *uuid.UUID, targetType string,
	targetID *uuid.UUID, details any, requestID, clientIP string) error {
	b, err := json.Marshal(details)
	if err != nil || details == nil {
		b = []byte("{}")
	}
	return tx.Exec(script.InsertAudit, adminID, action, tenantID, targetType, targetID, string(b), requestID, clientIP).Error
}

func (Repository) ListAudit(tx *gorm.DB, f model.AuditFilter, p pagination.Params) ([]model.AuditEntry, error) {
	var out []model.AuditEntry
	a := nullStr(f.Action)
	return out, tx.Raw(script.ListAudit, f.TenantID, f.TenantID, f.AdminUserID, f.AdminUserID, a, a,
		p.FetchLimit(), p.Offset()).Scan(&out).Error
}

// ---------------------------------------------------------------- overview --

func (Repository) Overview(tx *gorm.DB) (*model.Overview, error) {
	out := model.Overview{Tenants: map[string]int{}}
	var counts []struct {
		Status string `gorm:"column:status"`
		N      int    `gorm:"column:n"`
	}
	if err := tx.Raw(script.TenantCounts).Scan(&counts).Error; err != nil {
		return nil, err
	}
	for _, c := range counts {
		out.Tenants[c.Status] = c.N
	}
	var row struct {
		ActiveSupport int `gorm:"column:active_support"`
		Terminals     int `gorm:"column:terminals"`
		PairedDevices int `gorm:"column:paired_devices"`
		Seen24h       int `gorm:"column:seen_24h"`
	}
	if err := tx.Raw(script.OverviewCounts).Scan(&row).Error; err != nil {
		return nil, err
	}
	out.ActiveSupport, out.Terminals, out.PairedDevices, out.DevicesSeen24h = row.ActiveSupport, row.Terminals, row.PairedDevices, row.Seen24h
	return &out, nil
}
