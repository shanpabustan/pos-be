// Package service: webhooks, external ids, CSV imports and the
// middleware.IdempotencyStore implementation.
package service

import (
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules/integration/model"
	"golang-template-v3.2/internal/modules/integration/repository"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/sqlx"
	encrypDecryptV1 "golang-template-v3.2/pkg/middleware/encryption/v1"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const MaxImportRows = 50000

// required CSV columns per import type
var importColumns = map[string][]string{
	"products":      {"code", "name", "base_uom_code", "tax_category_code"},
	"prices":        {"price_list_code", "sku", "uom_code", "price"},
	"opening_stock": {"location_code", "sku", "qty"},
	"customers":     {"name"},
}

type Service struct {
	db        *database.DB
	repo      *repository.Repository
	secretKey string
}

func New(db *database.DB, repo *repository.Repository, secretKey string) *Service {
	return &Service{db: db, repo: repo, secretKey: secretKey}
}

// ---------------------------------------------------------------- webhooks --

func (s *Service) Webhooks(ctx context.Context) ([]model.Webhook, error) {
	out, err := database.Read(ctx, s.db, s.repo.ListWebhooks)
	return sqlx.OrEmpty(out), err
}

func (s *Service) Webhook(ctx context.Context, id uuid.UUID) (*model.Webhook, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.Webhook, error) { return s.repo.GetWebhook(tx, id) })
}

// newSecret returns a signing secret and its ciphertext (template AES, SECRET_KEY).
func (s *Service) newSecret() (string, string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	secret := "whsec_" + hex.EncodeToString(b)
	cipher, err := encrypDecryptV1.EncryptV1(secret, s.secretKey)
	if err != nil {
		return "", "", apperror.Internal(err)
	}
	return secret, cipher, nil
}

// CreateWebhook returns the signing secret once; only ciphertext is stored.
func (s *Service) CreateWebhook(ctx context.Context, in model.CreateWebhookRequest) (*model.Webhook, error) {
	secret, cipher, err := s.newSecret()
	if err != nil {
		return nil, err
	}
	w, err := database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Webhook, error) { return s.repo.InsertWebhook(tx, in, cipher) })
	if w != nil {
		w.Secret = secret
	}
	return w, err
}

func (s *Service) UpdateWebhook(ctx context.Context, id uuid.UUID, in model.UpdateWebhookRequest) (*model.Webhook, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Webhook, error) { return s.repo.UpdateWebhook(tx, id, in) })
}

func (s *Service) RotateSecret(ctx context.Context, id uuid.UUID, _ struct{}) (*model.Webhook, error) {
	secret, cipher, err := s.newSecret()
	if err != nil {
		return nil, err
	}
	w, err := database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Webhook, error) { return s.repo.RotateSecret(tx, id, cipher) })
	if w != nil {
		w.Secret = secret
	}
	return w, err
}

func (s *Service) DeleteWebhook(ctx context.Context, id uuid.UUID, _ struct{}) (map[string]bool, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (map[string]bool, error) {
		return map[string]bool{"deleted": true}, s.repo.DeleteWebhook(tx, id)
	})
}

func (s *Service) Deliveries(id uuid.UUID) func(context.Context, model.DeliveryFilter, pagination.Params) ([]model.Delivery, pagination.Meta, error) {
	return func(ctx context.Context, f model.DeliveryFilter, p pagination.Params) ([]model.Delivery, pagination.Meta, error) {
		return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Delivery, error) { return s.repo.ListDeliveries(tx, id, f, p) })
	}
}

// ----------------------------------------------------------- external refs --

func (s *Service) FindRefs(ctx context.Context, f model.ExternalRefFilter, p pagination.Params) ([]model.ExternalRef, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.ExternalRef, error) { return s.repo.FindRefs(tx, f, p) })
}

func (s *Service) PutRef(ctx context.Context, in model.PutExternalRefRequest) (*model.ExternalRef, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.ExternalRef, error) { return s.repo.UpsertRef(tx, in) })
}

func (s *Service) DeleteRef(ctx context.Context, id uuid.UUID, _ struct{}) (map[string]bool, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (map[string]bool, error) {
		return map[string]bool{"deleted": true}, s.repo.DeleteRef(tx, id)
	})
}

// ----------------------------------------------------------------- imports --

// Import loads a CSV (header row required) in one transaction. Each row runs
// in a savepoint: bad rows are recorded in import_job_errors and the rest
// still commit (status partially_completed).
func (s *Service) Import(ctx context.Context, jobType, fileName string, r io.Reader) (*model.ImportJob, error) {
	required, ok := importColumns[jobType]
	if !ok {
		return nil, apperror.BadRequest("type must be one of: products, prices, opening_stock, customers")
	}
	rd := csv.NewReader(r)
	rd.TrimLeadingSpace = true
	header, err := rd.Read()
	if err != nil {
		return nil, apperror.BadRequest("cannot read the CSV header").Wrap(err)
	}
	for i := range header {
		header[i] = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(header[i], "\xef\xbb\xbf")))
	}
	for _, col := range required {
		if !contains(header, col) {
			return nil, apperror.BadRequest("missing required column '" + col + "'")
		}
	}

	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.ImportJob, error) {
		jobID, err := s.repo.InsertJob(tx, jobType, fileName)
		if err != nil {
			return nil, err
		}
		total, okRows, failed := 0, 0, 0
		for {
			rec, err := rd.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			total++
			if total > MaxImportRows {
				return nil, apperror.BadRequest("file has more than the maximum rows per import")
			}
			row := map[string]string{}
			if err == nil {
				for i, h := range header {
					if i < len(rec) {
						row[h] = strings.TrimSpace(rec[i])
					}
				}
			}
			rowJSON, _ := json.Marshal(row)
			if err != nil {
				failed++
				if e := s.repo.InsertJobError(tx, jobID, total, "malformed CSV row: "+err.Error(), string(rowJSON)); e != nil {
					return nil, e
				}
				continue
			}
			if e := tx.Exec("SAVEPOINT import_row").Error; e != nil {
				return nil, e
			}
			if rowErr := s.repo.ImportRow(tx, jobType, jobID, row); rowErr != nil {
				if e := tx.Exec("ROLLBACK TO SAVEPOINT import_row").Error; e != nil {
					return nil, e
				}
				failed++
				if e := s.repo.InsertJobError(tx, jobID, total, database.MapError(rowErr).Message, string(rowJSON)); e != nil {
					return nil, e
				}
				continue
			}
			if e := tx.Exec("RELEASE SAVEPOINT import_row").Error; e != nil {
				return nil, e
			}
			okRows++
		}
		status := "completed"
		switch {
		case total == 0 || okRows == 0 && failed > 0:
			status = "failed"
		case failed > 0:
			status = "partially_completed"
		}
		if err := s.repo.FinishJob(tx, jobID, status, total, okRows, failed); err != nil {
			return nil, err
		}
		return s.repo.GetJob(tx, jobID)
	})
}

func (s *Service) Job(ctx context.Context, id uuid.UUID) (*model.ImportJob, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.ImportJob, error) { return s.repo.GetJob(tx, id) })
}

func (s *Service) Jobs(ctx context.Context, _ struct{}, p pagination.Params) ([]model.ImportJob, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.ImportJob, error) { return s.repo.ListJobs(tx, p) })
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// ------------------------------------------------------------ idempotency --

// IdempotencyStore implements middleware.IdempotencyStore on
// integration.idempotency_keys (one short transaction per call).
type IdempotencyStore struct{ s *Service }

func (s *Service) IdempotencyStore() *IdempotencyStore { return &IdempotencyStore{s: s} }

var _ middleware.IdempotencyStore = (*IdempotencyStore)(nil)

func (st *IdempotencyStore) Begin(ctx context.Context, key, hash, method, path string) (*middleware.StoredResponse, error) {
	var out *middleware.StoredResponse
	err := st.s.db.Tx(ctx, func(tx *gorm.DB) error {
		inserted, err := st.s.repo.ClaimKey(tx, key, hash, method, path)
		if err != nil || inserted {
			return err
		}
		row, err := st.s.repo.GetKey(tx, key)
		if err != nil {
			return err
		}
		switch {
		case row.Expired:
			return st.s.repo.RetakeKey(tx, key, hash)
		case row.RequestHash != hash:
			return apperror.New(422, apperror.CodeConflict, "Idempotency-Key was already used for a different request")
		case row.ResponseStatus != nil:
			body := []byte("{}")
			if row.ResponseBody != nil {
				body = []byte(*row.ResponseBody)
			}
			out = &middleware.StoredResponse{Status: *row.ResponseStatus, Body: body}
			return nil
		case row.Locked:
			return apperror.Conflict("a request with this Idempotency-Key is still in progress")
		default: // stale in-flight lock: take over
			return st.s.repo.RetakeKey(tx, key, hash)
		}
	})
	return out, err
}

func (st *IdempotencyStore) Complete(ctx context.Context, key string, status int, body []byte) error {
	if !json.Valid(body) {
		body = []byte(`{}`)
	}
	return st.s.db.Tx(ctx, func(tx *gorm.DB) error { return st.s.repo.CompleteKey(tx, key, status, string(body)) })
}

func (st *IdempotencyStore) Release(ctx context.Context, key string) error {
	return st.s.db.Tx(ctx, func(tx *gorm.DB) error { return st.s.repo.ReleaseKey(tx, key) })
}
