package service

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"golang-template-v3.2/internal/modules/platformadmin/model"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/reqctx"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Limit keys the console may override per tenant. max_staff is soft
// (reported, never blocked); the others are enforced by database triggers.
var limitKeys = map[string]bool{"max_locations": true, "max_terminals": true, "max_staff": true}

// ---------------------------------------------------------------- plans --

// UpdatePlan edits a plan (price, limits, modules, trial/grace days) or
// retires it (is_active=false: no new subscriptions; existing ones keep it).
// Limit and module changes apply to every tenant on the plan immediately.
func (s *Service) UpdatePlan(ctx context.Context, id uuid.UUID, in model.UpdatePlanRequest) (out []model.Plan, err error) {
	if in.Limits != nil {
		if err := checkLimits(in.Limits); err != nil {
			return nil, err
		}
	}
	err = s.tx(ctx, func(tx *gorm.DB) error {
		if in.IncludedModules != nil {
			if err := s.checkModules(tx, in.IncludedModules, true); err != nil {
				return err
			}
		}
		if err := s.repo.UpdatePlan(tx, id, in); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, "plan.update", nil, "plan", &id, in); err != nil {
			return err
		}
		out, err = s.repo.ListPlans(tx)
		return err
	})
	if err == nil {
		s.members.DeleteFunc(func(string) bool { return true }) // module lists may have changed
	}
	return
}

// --------------------------------------------------------- subscriptions --

func (s *Service) Subscription(ctx context.Context, tenantID uuid.UUID) (*model.SubscriptionDetail, error) {
	out := &model.SubscriptionDetail{}
	err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error { return s.subscriptionDetail(tx, tenantID, out) })
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) subscriptionDetail(tx *gorm.DB, tenantID uuid.UUID, out *model.SubscriptionDetail) error {
	if _, err := s.repo.GetTenant(tx, tenantID); err != nil {
		return err
	}
	subs, err := s.repo.TenantSubscriptions(tx, tenantID)
	if err != nil {
		return err
	}
	out.History = []model.Subscription{}
	for i := range subs {
		if out.Current == nil && (subs[i].Status == "trialing" || subs[i].Status == "active" || subs[i].Status == "past_due") {
			out.Current = &subs[i]
		}
		out.History = append(out.History, subs[i])
	}
	if out.Events, err = s.repo.SubscriptionEvents(tx, tenantID); err != nil {
		return err
	}
	if out.Payments, err = s.repo.Payments(tx, tenantID, pagination.Params{Page: 1, Limit: 20}); err != nil {
		return err
	}
	if out.Events == nil {
		out.Events = []model.SubscriptionEvent{}
	}
	if out.Payments == nil {
		out.Payments = []model.Payment{}
	}
	if len(out.Payments) > 20 {
		out.Payments = out.Payments[:20]
	}
	return nil
}

// Subscriptions lists subscriptions across tenants (dashboard tables:
// status=live|past_due|..., plan_code, ending_within_days).
func (s *Service) Subscriptions(ctx context.Context, f model.SubscriptionFilter, p pagination.Params) ([]model.Subscription, pagination.Meta, error) {
	return paged(ctx, s, p, func(tx *gorm.DB) ([]model.Subscription, error) { return s.repo.ListSubscriptions(tx, f, p) })
}

// subscriptionAction runs one lifecycle action, audits it and returns the
// tenant's subscription detail.
func (s *Service) subscriptionAction(ctx context.Context, tenantID uuid.UUID, action string, details any,
	fn func(tx *gorm.DB, actor uuid.UUID) error) (*model.SubscriptionDetail, error) {
	rc := reqctx.From(ctx)
	out := &model.SubscriptionDetail{}
	err := s.tx(ctx, func(tx *gorm.DB) error {
		if _, err := s.repo.GetTenant(tx, tenantID); err != nil {
			return err
		}
		if err := fn(tx, rc.UserID); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, action, &tenantID, "tenant", &tenantID, details); err != nil {
			return err
		}
		return s.subscriptionDetail(tx, tenantID, out)
	})
	if err != nil {
		return nil, err
	}
	s.forgetTenant(tenantID) // status may have changed (suspension lifted / applied)
	return out, nil
}

func (s *Service) ExtendSubscription(ctx context.Context, tenantID uuid.UUID, in model.ExtendRequest) (*model.SubscriptionDetail, error) {
	return s.subscriptionAction(ctx, tenantID, "subscription.extend", in, func(tx *gorm.DB, actor uuid.UUID) error {
		return s.repo.Extend(tx, tenantID, in, actor)
	})
}

func (s *Service) CancelSubscription(ctx context.Context, tenantID uuid.UUID, in model.CancelRequest) (*model.SubscriptionDetail, error) {
	return s.subscriptionAction(ctx, tenantID, "subscription.cancel", in, func(tx *gorm.DB, actor uuid.UUID) error {
		return s.repo.Cancel(tx, tenantID, in, actor)
	})
}

func (s *Service) ReactivateSubscription(ctx context.Context, tenantID uuid.UUID, in model.ReactivateRequest) (*model.SubscriptionDetail, error) {
	return s.subscriptionAction(ctx, tenantID, "subscription.reactivate", in, func(tx *gorm.DB, actor uuid.UUID) error {
		return s.repo.Reactivate(tx, tenantID, in, actor)
	})
}

// RecordPayment (manual billing) extends the paid period by `periods`
// billing periods and lifts a billing suspension.
func (s *Service) RecordPayment(ctx context.Context, tenantID uuid.UUID, in model.PaymentRequest) (*model.SubscriptionDetail, error) {
	return s.subscriptionAction(ctx, tenantID, "subscription.payment", in, func(tx *gorm.DB, actor uuid.UUID) error {
		_, err := s.repo.RecordPayment(tx, tenantID, in, actor)
		return err
	})
}

func (s *Service) PaymentsFor(tenantID uuid.UUID) func(context.Context, struct{}, pagination.Params) ([]model.Payment, pagination.Meta, error) {
	return func(ctx context.Context, _ struct{}, p pagination.Params) ([]model.Payment, pagination.Meta, error) {
		return paged(ctx, s, p, func(tx *gorm.DB) ([]model.Payment, error) { return s.repo.Payments(tx, tenantID, p) })
	}
}

// SetLimits records the tenant's deal on its live subscription: limit
// overrides (null removes one) and add-on modules (replaces the list).
func (s *Service) SetLimits(ctx context.Context, tenantID uuid.UUID, in model.LimitsRequest) (*model.SubscriptionDetail, error) {
	for k, v := range in.LimitOverrides {
		if !limitKeys[k] {
			return nil, apperror.BusinessRule("unknown limit " + k + " (use max_locations, max_terminals or max_staff)")
		}
		if v != nil && *v < 0 {
			return nil, apperror.BusinessRule(k + " cannot be negative")
		}
	}
	return s.subscriptionAction(ctx, tenantID, "subscription.limits", in, func(tx *gorm.DB, actor uuid.UUID) error {
		sub, err := s.repo.LiveSubscriptionID(tx, tenantID)
		if err != nil {
			return err
		}
		if sub == nil {
			return apperror.BusinessRule("tenant has no live subscription; set a plan first")
		}
		if in.AddonModules != nil {
			if err := s.checkModules(tx, *in.AddonModules, false); err != nil {
				return err
			}
		}
		cur, err := s.repo.CurrentOverrides(tx, tenantID, *sub)
		if err != nil {
			return err
		}
		for k, v := range in.LimitOverrides {
			if v == nil {
				delete(cur, k)
			} else {
				cur[k] = *v
			}
		}
		if err := s.repo.SetLimits(tx, tenantID, *sub, cur, in.AddonModules, in.Notes); err != nil {
			return err
		}
		return s.repo.LogEvent(tx, tenantID, *sub, "limits_changed",
			map[string]any{"limit_overrides": cur, "addon_modules": in.AddonModules}, actor)
	})
}

// ------------------------------------------------------------------ usage --

// Usage compares what a tenant uses with what its subscription allows.
func (s *Service) Usage(ctx context.Context, tenantID uuid.UUID) (*model.Usage, error) {
	var row *model.UsageRow
	var sales []model.SalesTotal
	err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		var err error
		if row, err = s.repo.Usage(tx, tenantID); err != nil {
			return err
		}
		sales, err = s.repo.UsageSales(tx, tenantID)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := &model.Usage{TenantID: tenantID, Limits: map[string]*int64{}, OverLimit: []string{},
		Used: map[string]int64{"locations": row.Locations, "terminals": row.Terminals, "staff": row.Staff,
			"paired_devices": row.PairedDevices, "products": row.Products},
		Sales: sales, LastSaleAt: row.LastSaleAt, LastDeviceSeenAt: row.LastDeviceAt}
	if out.Sales == nil {
		out.Sales = []model.SalesTotal{}
	}
	limits := map[string]any{}
	if len(row.Limits) > 0 && string(row.Limits) != "null" {
		out.Limited = true
		_ = json.Unmarshal(row.Limits, &limits)
	}
	usedFor := map[string]int64{"max_locations": row.Locations, "max_terminals": row.Terminals, "max_staff": row.Staff}
	for k := range limitKeys {
		out.Limits[k] = nil
		if f, ok := limits[k].(float64); ok {
			v := int64(f)
			out.Limits[k] = &v
			if usedFor[k] > v {
				out.OverLimit = append(out.OverLimit, k)
			}
		}
	}
	sort.Strings(out.OverLimit)
	out.Modules.Enabled = []string(row.Enabled)
	out.Modules.OutsidePlan = []string{}
	if row.HasAllowed {
		out.Modules.Allowed = []string(row.Allowed)
		allowed := map[string]bool{"retail_core": true}
		for _, m := range row.Allowed {
			allowed[m] = true
		}
		for _, m := range row.Enabled {
			if !allowed[m] {
				out.Modules.OutsidePlan = append(out.Modules.OutsidePlan, m)
			}
		}
	}
	if out.Modules.Enabled == nil {
		out.Modules.Enabled = []string{}
	}
	return out, nil
}

// --------------------------------------------------------------- settings --

func intp(v int) *int { return &v }

// SettingsCatalog lists the tenant settings the platform knows about.
var SettingsCatalog = []model.SettingDef{
	{Key: "catalog.ranged_by_default", Type: "bool", Default: true,
		Description: "Open assortment (true): products are carried at every site unless de-ranged. Closed (false): only where ranged."},
	{Key: "inventory.allow_negative_stock", Type: "bool", Default: true,
		Description: "Allow sales and transfers to take stock below zero."},
	{Key: "pos.offline_max_hours", Type: "int", Default: 72, Min: intp(1), Max: intp(720),
		Description: "How long a POS may run offline (and keep its offline PIN roster)."},
	{Key: "pos.offline_pin_login", Type: "bool", Default: true,
		Description: "Let paired devices sign staff in with their PIN while offline."},
	{Key: "pos.receipt_block_size", Type: "int", Default: 500, Min: intp(50), Max: intp(5000),
		Description: "Receipt numbers a terminal reserves at a time for offline use."},
}

var settingKeyRe = regexp.MustCompile(`^[a-z0-9_]+(\.[a-z0-9_]+)+$`)

func settingDef(key string) *model.SettingDef {
	for i := range SettingsCatalog {
		if SettingsCatalog[i].Key == key {
			return &SettingsCatalog[i]
		}
	}
	return nil
}

func (s *Service) SettingsCatalogList(context.Context) ([]model.SettingDef, error) {
	return SettingsCatalog, nil
}

// Settings returns every known setting (stored value or default) plus any
// other keys the tenant has.
func (s *Service) Settings(ctx context.Context, tenantID uuid.UUID) ([]model.TenantSetting, error) {
	var rows []model.TenantSetting
	err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		if _, err := s.repo.GetTenant(tx, tenantID); err != nil {
			return err
		}
		var err error
		rows, err = s.repo.Settings(tx, tenantID)
		return err
	})
	if err != nil {
		return nil, err
	}
	stored := map[string]model.TenantSetting{}
	for _, r := range rows {
		stored[r.Key] = r
	}
	out := []model.TenantSetting{}
	for _, d := range SettingsCatalog {
		if r, ok := stored[d.Key]; ok {
			r.Known = true
			out = append(out, r)
			delete(stored, d.Key)
			continue
		}
		b, _ := json.Marshal(d.Default)
		out = append(out, model.TenantSetting{Key: d.Key, Value: b, Known: true, IsDefault: true})
	}
	for _, r := range rows {
		if _, ok := stored[r.Key]; ok {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *Service) PutSetting(ctx context.Context, tenantID uuid.UUID, key string, in model.PutSettingRequest) (*model.TenantSetting, error) {
	if !settingKeyRe.MatchString(key) {
		return nil, apperror.BadRequest("setting keys look like 'area.name' (lowercase, digits, underscores)")
	}
	if err := validateSetting(key, in.Value); err != nil {
		return nil, err
	}
	var out *model.TenantSetting
	err := s.db.PlatformTenantTx(ctx, tenantID, func(tx *gorm.DB) error {
		if _, err := s.repo.GetTenant(tx, tenantID); err != nil {
			return err
		}
		var err error
		if out, err = s.repo.UpsertSetting(tx, tenantID, key, in.Value); err != nil {
			return err
		}
		return s.audit(ctx, tx, "tenant.setting", &tenantID, "setting", nil, map[string]any{"key": key, "value": in.Value})
	})
	if out != nil {
		out.Known = settingDef(key) != nil
	}
	return out, err
}

func (s *Service) DeleteSetting(ctx context.Context, tenantID uuid.UUID, key string) (map[string]any, error) {
	err := s.db.PlatformTenantTx(ctx, tenantID, func(tx *gorm.DB) error {
		if _, err := s.repo.GetTenant(tx, tenantID); err != nil {
			return err
		}
		if err := s.repo.DeleteSetting(tx, tenantID, key); err != nil {
			return err
		}
		return s.audit(ctx, tx, "tenant.setting_reset", &tenantID, "setting", nil, map[string]any{"key": key})
	})
	return map[string]any{"key": key, "reset": true}, err
}

func validateSetting(key string, raw json.RawMessage) error {
	d := settingDef(key)
	if d == nil {
		var v any
		if json.Unmarshal(raw, &v) != nil {
			return apperror.BadRequest("value must be JSON")
		}
		return nil
	}
	bad := func(msg string) error {
		return apperror.Validation([]apperror.FieldError{{Field: "value", Rule: d.Type, Message: msg}})
	}
	switch d.Type {
	case "bool":
		var b bool
		if json.Unmarshal(raw, &b) != nil {
			return bad(key + " must be true or false")
		}
	case "int":
		var f float64
		if json.Unmarshal(raw, &f) != nil || f != float64(int(f)) {
			return bad(key + " must be a whole number")
		}
		if (d.Min != nil && int(f) < *d.Min) || (d.Max != nil && int(f) > *d.Max) {
			return bad(key + " is out of range")
		}
	}
	return nil
}

// ---------------------------------------------------------------- helpers --

func checkLimits(l map[string]any) error {
	for k, v := range l {
		if !limitKeys[k] {
			return apperror.BusinessRule("unknown limit " + k + " (use max_locations, max_terminals or max_staff)")
		}
		if f, ok := v.(float64); !ok || f < 0 || f != float64(int(f)) {
			return apperror.BusinessRule(k + " must be a whole number >= 0")
		}
	}
	return nil
}

func (s *Service) checkModules(tx *gorm.DB, codes []string, allowCore bool) error {
	var check []string
	for _, c := range codes {
		if allowCore && c == "retail_core" {
			continue
		}
		check = append(check, c)
	}
	if len(check) == 0 {
		return nil
	}
	n, err := s.repo.CountModules(tx, check)
	if err != nil {
		return err
	}
	if n != len(dedupe(check)) {
		return apperror.BusinessRule("unknown or core module in: " + strings.Join(check, ", "))
	}
	return nil
}

func dedupe(in []string) map[string]bool {
	m := map[string]bool{}
	for _, v := range in {
		m[v] = true
	}
	return m
}
