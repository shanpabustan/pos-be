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

// ---------------------------------------------------------------- plans --

func (Repository) UpdatePlan(tx *gorm.DB, id uuid.UUID, in model.UpdatePlanRequest) error {
	var limits any
	if in.Limits != nil {
		b, _ := json.Marshal(in.Limits)
		limits = string(b)
	}
	var mods any
	if in.IncludedModules != nil {
		mods = pgtype.TextArray(in.IncludedModules)
	}
	var row database.IDRow
	return database.UpdateVersioned(tx, &row, "plan", script.UpdatePlan,
		[]any{in.Name, in.Description, in.Price, in.CurrencyCode, in.BillingPeriod, in.TrialDays, in.GraceDays,
			limits, mods, in.IsActive, id, in.Version}, script.PlanExists, id)
}

// --------------------------------------------------------- subscriptions --

func (Repository) TenantSubscriptions(tx *gorm.DB, tenantID uuid.UUID) ([]model.Subscription, error) {
	var out []model.Subscription
	return out, tx.Raw(script.TenantSubscriptions, tenantID).Scan(&out).Error
}

func (Repository) ListSubscriptions(tx *gorm.DB, f model.SubscriptionFilter, p pagination.Params) ([]model.Subscription, error) {
	st, plan := nullStr(f.Status), nullStr(f.PlanCode)
	var days any
	if f.EndingWithinDays > 0 {
		days = f.EndingWithinDays
	}
	var out []model.Subscription
	return out, tx.Raw(script.ListSubscriptions, st, st, st, plan, plan, days, days, p.FetchLimit(), p.Offset()).Scan(&out).Error
}

func (Repository) SubscriptionEvents(tx *gorm.DB, tenantID uuid.UUID) ([]model.SubscriptionEvent, error) {
	var out []model.SubscriptionEvent
	return out, tx.Raw(script.SubscriptionEvents, tenantID).Scan(&out).Error
}

func (Repository) Payments(tx *gorm.DB, tenantID uuid.UUID, p pagination.Params) ([]model.Payment, error) {
	var out []model.Payment
	return out, tx.Raw(script.Payments, tenantID, p.FetchLimit(), p.Offset()).Scan(&out).Error
}

func (Repository) Extend(tx *gorm.DB, tenantID uuid.UUID, in model.ExtendRequest, actor uuid.UUID) error {
	_, err := database.ScanID(tx.Raw(script.ExtendSubscription, tenantID, in.Until, in.Reason, actor), "subscription")
	return err
}

func (Repository) Cancel(tx *gorm.DB, tenantID uuid.UUID, in model.CancelRequest, actor uuid.UUID) error {
	_, err := database.ScanID(tx.Raw(script.CancelSubscription, tenantID, in.AtPeriodEnd, in.Reason, actor), "subscription")
	return err
}

func (Repository) Reactivate(tx *gorm.DB, tenantID uuid.UUID, in model.ReactivateRequest, actor uuid.UUID) error {
	_, err := database.ScanID(tx.Raw(script.ReactivateSubscription, tenantID, in.PeriodEnd, actor), "subscription")
	return err
}

func (Repository) RecordPayment(tx *gorm.DB, tenantID uuid.UUID, in model.PaymentRequest, actor uuid.UUID) (uuid.UUID, error) {
	periods := in.Periods
	if periods == 0 {
		periods = 1
	}
	return database.ScanID(tx.Raw(script.RecordPayment, tenantID, in.Amount, in.CurrencyCode, periods, in.Method,
		in.Reference, in.PaidAt, in.Notes, actor), "payment")
}

func (Repository) LiveSubscriptionID(tx *gorm.DB, tenantID uuid.UUID) (*uuid.UUID, error) {
	var rows []database.IDRow
	if err := tx.Raw(script.LiveSubscriptionID, tenantID).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0].ID, nil
}

func (Repository) CurrentOverrides(tx *gorm.DB, tenantID, subID uuid.UUID) (map[string]any, error) {
	var raw pgtype.JSON
	if err := tx.Raw(script.CurrentOverrides, tenantID, subID).Row().Scan(&raw); err != nil {
		return nil, err
	}
	out := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out, nil
}

func (Repository) SetLimits(tx *gorm.DB, tenantID, subID uuid.UUID, overrides map[string]any, addons *[]string, notes *string) error {
	b, _ := json.Marshal(overrides)
	var mods any
	if addons != nil {
		mods = pgtype.TextArray(*addons)
	}
	return tx.Exec(script.SetLimits, string(b), mods, notes, tenantID, subID).Error
}

func (Repository) CountModules(tx *gorm.DB, codes []string) (int, error) {
	var n int
	return n, tx.Raw(script.ModuleExists, pgtype.TextArray(codes)).Row().Scan(&n)
}

func (Repository) LogEvent(tx *gorm.DB, tenantID, subID uuid.UUID, event string, details any, actor uuid.UUID) error {
	b, _ := json.Marshal(details)
	return tx.Exec(script.LogEvent, tenantID, subID, event, string(b), actor).Error
}

// ------------------------------------------------------------------ usage --

func (Repository) Usage(tx *gorm.DB, tenantID uuid.UUID) (*model.UsageRow, error) {
	var u model.UsageRow
	return &u, database.ScanOne(tx.Raw(script.Usage, tenantID), &u, "tenant")
}

func (Repository) UsageSales(tx *gorm.DB, tenantID uuid.UUID) ([]model.SalesTotal, error) {
	var out []model.SalesTotal
	return out, tx.Raw(script.UsageSales, tenantID).Scan(&out).Error
}

// --------------------------------------------------------------- settings --

func (Repository) Settings(tx *gorm.DB, tenantID uuid.UUID) ([]model.TenantSetting, error) {
	var out []model.TenantSetting
	return out, tx.Raw(script.TenantSettings, tenantID).Scan(&out).Error
}

func (Repository) UpsertSetting(tx *gorm.DB, tenantID uuid.UUID, key string, value []byte) (*model.TenantSetting, error) {
	var s model.TenantSetting
	return &s, database.ScanOne(tx.Raw(script.UpsertSetting, tenantID, key, string(value)), &s, "setting")
}

func (Repository) DeleteSetting(tx *gorm.DB, tenantID uuid.UUID, key string) error {
	return tx.Exec(script.DeleteSetting, tenantID, key).Error
}

// -------------------------------------------------------------- dashboard --

func (Repository) Dashboard(tx *gorm.DB, out *model.Overview) error {
	var counts []struct {
		Status string `gorm:"column:status"`
		N      int    `gorm:"column:n"`
	}
	if err := tx.Raw(script.SubscriptionCounts).Scan(&counts).Error; err != nil {
		return err
	}
	out.Subscriptions = map[string]int{}
	for _, c := range counts {
		out.Subscriptions[c.Status] = c.N
	}
	steps := []struct {
		sql string
		dst any
	}{
		{script.ByPlan, &out.ByPlan}, {script.MRR, &out.MRR}, {script.Paid30d, &out.Paid30d},
		{script.Sales30d, &out.Sales30d}, {script.TrialsEnding, &out.TrialsEnding},
		{script.RenewalsDue, &out.RenewalsDue}, {script.PastDue, &out.PastDue},
	}
	for _, st := range steps {
		if err := tx.Raw(st.sql).Scan(st.dst).Error; err != nil {
			return err
		}
	}
	return tx.Raw(script.NewThisMonth).Row().Scan(&out.NewThisMonth)
}
