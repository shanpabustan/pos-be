package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/integration/model"
	"golang-template-v3.2/internal/modules/integration/script"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/pgtype"
	"golang-template-v3.2/internal/shared/sqlx"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

// ---------------------------------------------------------------- webhooks --

func (Repository) ListWebhooks(tx *gorm.DB) ([]model.Webhook, error) {
	var out []model.Webhook
	return out, database.ScanAll(tx.Raw(script.ListWebhooks), &out)
}

func (Repository) GetWebhook(tx *gorm.DB, id uuid.UUID) (*model.Webhook, error) {
	var w model.Webhook
	return &w, database.ScanOne(tx.Raw(script.GetWebhook, id), &w, "webhook")
}

func (Repository) InsertWebhook(tx *gorm.DB, in model.CreateWebhookRequest, secretCipher string) (*model.Webhook, error) {
	var w model.Webhook
	return &w, database.ScanOne(tx.Raw(script.InsertWebhook, in.Name, in.URL, pgtype.TextArray(in.EventTypes),
		secretCipher, in.OrgUnitScope), &w, "webhook")
}

func (Repository) UpdateWebhook(tx *gorm.DB, id uuid.UUID, in model.UpdateWebhookRequest) (*model.Webhook, error) {
	var events any
	if in.EventTypes != nil {
		events = pgtype.TextArray(in.EventTypes)
	}
	var w model.Webhook
	return &w, database.UpdateVersioned(tx, &w, "webhook", script.UpdateWebhook,
		[]any{in.Name, in.URL, events, in.Status, in.Status, id, in.Version}, script.WebhookExists, id)
}

func (Repository) RotateSecret(tx *gorm.DB, id uuid.UUID, secretCipher string) (*model.Webhook, error) {
	var w model.Webhook
	return &w, database.ScanOne(tx.Raw(script.RotateSecret, secretCipher, id), &w, "webhook")
}

func (Repository) DeleteWebhook(tx *gorm.DB, id uuid.UUID) error {
	res := tx.Exec(script.DeleteWebhook, id)
	if res.Error == nil && res.RowsAffected == 0 {
		return apperror.NotFound("webhook")
	}
	return res.Error
}

func (Repository) ListDeliveries(tx *gorm.DB, id uuid.UUID, f model.DeliveryFilter, p pagination.Params) ([]model.Delivery, error) {
	st := sqlx.Str(f.Status)
	var out []model.Delivery
	return out, database.ScanAll(tx.Raw(script.ListDeliveries, id, st, st, p.FetchLimit(), p.Offset()), &out)
}

// ----------------------------------------------------------- external refs --

func (Repository) FindRefs(tx *gorm.DB, f model.ExternalRefFilter, p pagination.Params) ([]model.ExternalRef, error) {
	ext := sqlx.Str(f.ExternalID)
	var out []model.ExternalRef
	return out, database.ScanAll(tx.Raw(script.FindRefs, f.System, f.EntityType, ext, ext, f.EntityID, f.EntityID,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) UpsertRef(tx *gorm.DB, in model.PutExternalRefRequest) (*model.ExternalRef, error) {
	var r model.ExternalRef
	return &r, database.ScanOne(tx.Raw(script.UpsertRef, in.System, in.EntityType, in.EntityID, in.ExternalID,
		sqlx.JSON(in.Metadata)), &r, "external ref")
}

func (Repository) DeleteRef(tx *gorm.DB, id uuid.UUID) error {
	res := tx.Exec(script.DeleteRef, id)
	if res.Error == nil && res.RowsAffected == 0 {
		return apperror.NotFound("external ref")
	}
	return res.Error
}

// -------------------------------------------------------- idempotency keys --

type KeyRow struct {
	RequestHash    string  `gorm:"column:request_hash"`
	ResponseStatus *int    `gorm:"column:response_status"`
	ResponseBody   *string `gorm:"column:response_body"`
	Locked         bool    `gorm:"column:locked"`
	Expired        bool    `gorm:"column:expired"`
}

// ClaimKey returns true when the key was newly inserted.
func (Repository) ClaimKey(tx *gorm.DB, key, hash, method, path string) (bool, error) {
	var r struct {
		Key string `gorm:"column:key"`
	}
	res := tx.Raw(script.ClaimKey, key, hash, method, path).Scan(&r)
	return res.RowsAffected > 0, res.Error
}

func (Repository) GetKey(tx *gorm.DB, key string) (*KeyRow, error) {
	var r KeyRow
	return &r, database.ScanOne(tx.Raw(script.GetKey, key), &r, "idempotency key")
}

func (Repository) RetakeKey(tx *gorm.DB, key, hash string) error {
	return tx.Exec(script.RetakeKey, hash, key).Error
}

func (Repository) CompleteKey(tx *gorm.DB, key string, status int, body string) error {
	return tx.Exec(script.CompleteKey, status, body, key).Error
}

func (Repository) ReleaseKey(tx *gorm.DB, key string) error {
	return tx.Exec(script.ReleaseKey, key).Error
}

// ----------------------------------------------------------------- imports --

func (Repository) InsertJob(tx *gorm.DB, jobType, fileName string) (uuid.UUID, error) {
	return database.ScanID(tx.Raw(script.InsertJob, jobType, fileName), "import job")
}

func (Repository) FinishJob(tx *gorm.DB, id uuid.UUID, status string, total, ok, failed int) error {
	return tx.Exec(script.FinishJob, status, total, ok, failed, id).Error
}

func (Repository) GetJob(tx *gorm.DB, id uuid.UUID) (*model.ImportJob, error) {
	var j model.ImportJob
	if err := database.ScanOne(tx.Raw(script.GetJob, id), &j, "import job"); err != nil {
		return nil, err
	}
	return &j, database.ScanAll(tx.Raw(script.JobErrors, id), &j.Errors)
}

func (Repository) ListJobs(tx *gorm.DB, p pagination.Params) ([]model.ImportJob, error) {
	var out []model.ImportJob
	return out, database.ScanAll(tx.Raw(script.ListJobs, p.FetchLimit(), p.Offset()), &out)
}

func (Repository) InsertJobError(tx *gorm.DB, jobID uuid.UUID, rowNo int, msg, rowJSON string) error {
	return tx.Exec(script.InsertJobError, jobID, rowNo, msg, rowJSON).Error
}

// ImportRow applies one CSV row of the given job type. row maps header -> value.
func (Repository) ImportRow(tx *gorm.DB, jobType string, jobID uuid.UUID, row map[string]string) error {
	switch jobType {
	case "products":
		var exists bool
		if err := tx.Raw(script.ImportProductCheck, row["code"]).Scan(&exists).Error; err != nil {
			return err
		}
		if exists {
			return apperror.Conflict("product code already exists")
		}
		pid, err := database.ScanID(tx.Raw(script.ImportProductInsert, row["owner_org_unit_code"], row["code"], row["name"],
			row["category_code"], row["base_uom_code"], row["tax_category_code"]), "product (check base_uom_code / tax_category_code)")
		if err != nil {
			return err
		}
		sku := row["sku"]
		if sku == "" {
			sku = row["code"]
		}
		vid, err := database.ScanID(tx.Raw(script.ImportVariantInsert, pid, sku), "variant")
		if err != nil {
			return err
		}
		if bc := row["barcode"]; bc != "" {
			return tx.Exec(script.ImportBarcodeInsert, vid, bc).Error
		}
		return nil

	case "prices":
		minQty := row["min_qty"]
		if minQty == "" {
			minQty = "1"
		}
		if err := tx.Exec(script.ImportPriceClose, row["price_list_code"], row["sku"], row["uom_code"], minQty).Error; err != nil {
			return err
		}
		_, err := database.ScanID(tx.Raw(script.ImportPriceInsert, minQty, row["price"], row["price_list_code"], row["sku"],
			row["uom_code"]), "price list / sku / uom")
		return err

	case "opening_stock":
		var r struct {
			LocationID   uuid.UUID `gorm:"column:location_id"`
			VariantID    uuid.UUID `gorm:"column:variant_id"`
			TrackingMode string    `gorm:"column:tracking_mode"`
		}
		if err := database.ScanOne(tx.Raw(script.ImportStockResolve, row["location_code"], row["sku"]), &r, "location / sku"); err != nil {
			return err
		}
		var lot *uuid.UUID
		if r.TrackingMode == "lot" || row["lot_no"] != "" {
			if row["lot_no"] == "" {
				return apperror.BadRequest("lot_no is required for lot-tracked items")
			}
			id, err := database.ScanID(tx.Raw(script.ImportStockLot, r.VariantID, row["lot_no"], row["expiry_date"], row["unit_cost"]), "lot")
			if err != nil {
				return err
			}
			lot = &id
		}
		_, err := database.ScanID(tx.Raw(script.ImportStockPost, r.LocationID, r.VariantID, row["qty"], row["unit_cost"], lot, jobID), "movement")
		return err

	case "customers":
		_, err := database.ScanID(tx.Raw(script.ImportCustomer, row["customer_no"], row["name"], row["phone"], row["email"]), "customer")
		return err
	}
	return apperror.BadRequest("unknown import type " + jobType)
}
