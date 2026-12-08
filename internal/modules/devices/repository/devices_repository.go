package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/devices/model"
	"golang-template-v3.2/internal/modules/devices/script"
	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository struct{}

func New() Repository { return Repository{} }

func (Repository) TerminalVisible(tx *gorm.DB, terminalID uuid.UUID) error {
	_, err := database.ScanID(tx.Raw(script.TerminalVisible, terminalID), "terminal")
	return err
}

func (Repository) InsertCode(tx *gorm.DB, tenantID, terminalID uuid.UUID, codeHash string, expires any, by *uuid.UUID) error {
	if err := tx.Exec(script.ExpireOpenCodes, tenantID, terminalID).Error; err != nil {
		return err
	}
	return tx.Exec(script.InsertCode, tenantID, terminalID, codeHash, expires, by).Error
}

func (Repository) FindCode(tx *gorm.DB, codeHash string) (*model.PairingRow, error) {
	var rows []model.PairingRow
	if err := tx.Raw(script.FindCode, codeHash).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (Repository) Pair(tx *gorm.DB, p *model.PairingRow, in model.PairRequest, prefix, hash string) (uuid.UUID, error) {
	by := ""
	if p.CreatedBy != nil {
		by = p.CreatedBy.String()
	}
	if err := tx.Exec(script.RevokeLive, by, p.TenantID, p.TerminalID).Error; err != nil {
		return uuid.Nil, err
	}
	id, err := database.ScanID(tx.Raw(script.InsertDevice, p.TenantID, p.TerminalID, in.DeviceName, prefix, hash,
		in.Fingerprint, in.AppVersion, p.CreatedBy), "device")
	if err != nil {
		return uuid.Nil, err
	}
	if err := tx.Exec(script.ActivateTerminal, in.Fingerprint, in.AppVersion, p.TenantID, p.TerminalID).Error; err != nil {
		return uuid.Nil, err
	}
	return id, tx.Exec(script.UseCode, p.TenantID, p.CodeID).Error
}

func (Repository) Context(tx *gorm.DB, tenantID, terminalID uuid.UUID) (*model.DeviceContext, error) {
	var c model.DeviceContext
	return &c, database.ScanOne(tx.Raw(script.DeviceContext, tenantID, terminalID), &c, "terminal")
}

func (Repository) FindDeviceKey(tx *gorm.DB, prefix string) (*model.DeviceKeyRow, error) {
	var rows []model.DeviceKeyRow
	if err := tx.Raw(script.FindDeviceKey, prefix).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (Repository) TouchDevice(tx *gorm.DB, tenantID, deviceID uuid.UUID) error {
	return tx.Exec(script.TouchDevice, tenantID, deviceID).Error
}

func (Repository) ListDevices(tx *gorm.DB, terminalID uuid.UUID) ([]model.Device, error) {
	var out []model.Device
	return out, tx.Raw(script.ListDevices, terminalID).Scan(&out).Error
}

func (Repository) RevokeDevice(tx *gorm.DB, deviceID uuid.UUID) (string, error) {
	var rows []struct {
		KeyPrefix string `gorm:"column:key_prefix"`
	}
	if err := tx.Raw(script.RevokeDevice, deviceID).Scan(&rows).Error; err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", gorm.ErrRecordNotFound
	}
	return rows[0].KeyPrefix, nil
}

func (Repository) Member(tx *gorm.DB, tenantID, locationID uuid.UUID, byEmail bool, key string) (*model.LoginMember, error) {
	q := script.MemberByEmployeeCode
	if byEmail {
		q = script.MemberByEmail
	}
	var rows []model.LoginMember
	if err := tx.Raw(q, locationID, tenantID, key).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (Repository) PINFailed(tx *gorm.DB, tenantID, membershipID uuid.UUID, maxAttempts, lockMinutes int) error {
	return tx.Exec(script.PINFailed, maxAttempts, lockMinutes, tenantID, membershipID).Error
}

func (Repository) PINOK(tx *gorm.DB, tenantID, membershipID uuid.UUID) error {
	return tx.Exec(script.PINOK, tenantID, membershipID).Error
}

func (Repository) UpsertPIN(tx *gorm.DB, membershipID uuid.UUID, hash string) error {
	_, err := database.ScanID(tx.Raw(script.UpsertPIN, hash, membershipID), "membership with an employee code")
	return err
}

func (Repository) DeletePIN(tx *gorm.DB, membershipID uuid.UUID) error {
	return tx.Exec(script.DeletePIN, membershipID).Error
}

// ------------------------------------------------------------- offline mode --

func (Repository) OfflineRoster(tx *gorm.DB, locationID uuid.UUID) ([]model.OfflineMember, error) {
	var out []model.OfflineMember
	return out, tx.Raw(script.OfflineRoster, locationID).Scan(&out).Error
}

func (Repository) OfflineSettings(tx *gorm.DB, tenantID uuid.UUID) (*model.OfflineSettings, error) {
	var s model.OfflineSettings
	return &s, tx.Raw(script.OfflineSettings, tenantID, tenantID).Scan(&s).Error
}

func (Repository) ValidCashiers(tx *gorm.DB, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	strs := make([]string, len(ids))
	for i, id := range ids {
		strs[i] = id.String()
	}
	var rows []database.IDRow
	if err := tx.Raw(script.ValidCashiers, pgtype.TextArray(strs)).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := map[uuid.UUID]bool{}
	for _, r := range rows {
		out[r.ID] = true
	}
	return out, nil
}

func (Repository) SyncBatch(tx *gorm.DB, terminalID, batchID uuid.UUID, sales []byte) (*model.SyncBatch, error) {
	var b model.SyncBatch
	return &b, database.ScanOne(tx.Raw(script.SyncBatch, terminalID, batchID, string(sales)), &b, "sync batch")
}
