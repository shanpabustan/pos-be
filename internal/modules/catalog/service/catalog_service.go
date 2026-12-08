package service

import (
	"context"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/catalog/model"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/authz"
	"golang-template-v3.2/internal/shared/pagination"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	permManage = "catalog.manage"
	maxChanges = 1000
)

type Repository interface {
	ListProducts(tx *gorm.DB, f model.ProductFilter, visibleAt *uuid.UUID, p pagination.Params) ([]model.Product, error)
	GetProduct(tx *gorm.DB, id uuid.UUID) (*model.Product, error)
	InsertProduct(tx *gorm.DB, in model.CreateProductRequest, hasVariants bool) (*model.Product, error)
	UpdateProduct(tx *gorm.DB, id uuid.UUID, in model.UpdateProductRequest) (*model.Product, error)
	MarkHasVariants(tx *gorm.DB, productID uuid.UUID) error
	ListVariants(tx *gorm.DB, productID uuid.UUID) ([]model.Variant, error)
	InsertVariant(tx *gorm.DB, productID uuid.UUID, in model.CreateVariantRequest) (*model.Variant, error)
	ListBarcodesByProduct(tx *gorm.DB, productID uuid.UUID) ([]model.Barcode, error)
	InsertBarcode(tx *gorm.DB, variantID uuid.UUID, in model.CreateBarcodeRequest) (*model.Barcode, error)
	ListUoms(tx *gorm.DB) ([]model.Uom, error)
	ListCategories(tx *gorm.DB) ([]model.Category, error)
	ScanBarcode(tx *gorm.DB, locationID uuid.UUID, barcode string) (*model.ScanResult, error)
	ProductChanges(tx *gorm.DB, since int64, limit int) ([]model.Product, error)
	VariantChanges(tx *gorm.DB, since int64, limit int) ([]model.Variant, error)
	BarcodeChanges(tx *gorm.DB, since int64, limit int) ([]model.Barcode, error)
}

type Service struct {
	db   *database.DB
	repo Repository
}

func New(db *database.DB, repo Repository) *Service { return &Service{db: db, repo: repo} }

// --------------------------------------------------------------- products --

func (s *Service) ListProducts(ctx context.Context, f model.ProductFilter, visibleAt *uuid.UUID, p pagination.Params) ([]model.Product, pagination.Meta, error) {
	var rows []model.Product
	err := s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		var err error
		rows, err = s.repo.ListProducts(tx, f, visibleAt, p)
		return err
	})
	if err != nil {
		return nil, pagination.Meta{}, err
	}
	items, meta := pagination.Trim(rows, p)
	return items, meta, nil
}

func (s *Service) GetProduct(ctx context.Context, id uuid.UUID) (out *model.Product, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.loadProduct(tx, id)
		return err
	})
	return
}

// CreateProduct inserts product + variants + barcodes atomically. The
// caller needs catalog.manage at the owner node; the schema's policy trigger
// additionally blocks local creation where HQ forbids it (=> 403 POLICY_VIOLATION).
func (s *Service) CreateProduct(ctx context.Context, in model.CreateProductRequest) (out *model.Product, err error) {
	applyItemDefaults(&in)
	if len(in.Variants) == 0 {
		in.Variants = []model.CreateVariantRequest{{SKU: in.Code, IsDefault: true}}
	}
	if err := validateVariants(in.Variants); err != nil {
		return nil, err
	}

	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		if err := authz.RequireAt(ctx, tx, permManage, in.OwnerOrgUnitID); err != nil {
			return err
		}
		p, err := s.repo.InsertProduct(tx, in, len(in.Variants) > 1)
		if err != nil {
			return err
		}
		for _, vin := range in.Variants {
			v, err := s.repo.InsertVariant(tx, p.ID, vin)
			if err != nil {
				return err
			}
			for _, bin := range vin.Barcodes {
				if _, err := s.repo.InsertBarcode(tx, v.ID, bin); err != nil {
					return err
				}
			}
		}
		out, err = s.loadProduct(tx, p.ID)
		return err
	})
	return
}

func (s *Service) UpdateProduct(ctx context.Context, id uuid.UUID, in model.UpdateProductRequest) (out *model.Product, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		cur, err := s.repo.GetProduct(tx, id)
		if err != nil {
			return err
		}
		if err := authz.RequireAt(ctx, tx, permManage, cur.OwnerOrgUnitID); err != nil {
			return err
		}
		if _, err := s.repo.UpdateProduct(tx, id, in); err != nil {
			return err
		}
		out, err = s.loadProduct(tx, id)
		return err
	})
	return
}

func (s *Service) AddVariant(ctx context.Context, productID uuid.UUID, in model.CreateVariantRequest) (out *model.Product, err error) {
	if err := validateVariants([]model.CreateVariantRequest{in}); err != nil {
		return nil, err
	}
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		cur, err := s.repo.GetProduct(tx, productID)
		if err != nil {
			return err
		}
		if err := authz.RequireAt(ctx, tx, permManage, cur.OwnerOrgUnitID); err != nil {
			return err
		}
		v, err := s.repo.InsertVariant(tx, productID, in)
		if err != nil {
			return err
		}
		for _, bin := range in.Barcodes {
			if _, err := s.repo.InsertBarcode(tx, v.ID, bin); err != nil {
				return err
			}
		}
		if err := s.repo.MarkHasVariants(tx, productID); err != nil {
			return err
		}
		out, err = s.loadProduct(tx, productID)
		return err
	})
	return
}

func (s *Service) loadProduct(tx *gorm.DB, id uuid.UUID) (*model.Product, error) {
	p, err := s.repo.GetProduct(tx, id)
	if err != nil {
		return nil, err
	}
	variants, err := s.repo.ListVariants(tx, id)
	if err != nil {
		return nil, err
	}
	barcodes, err := s.repo.ListBarcodesByProduct(tx, id)
	if err != nil {
		return nil, err
	}
	byVariant := map[uuid.UUID][]model.Barcode{}
	for _, b := range barcodes {
		byVariant[b.VariantID] = append(byVariant[b.VariantID], b)
	}
	for i := range variants {
		variants[i].Barcodes = byVariant[variants[i].ID]
	}
	p.Variants = variants
	return p, nil
}

// --------------------------------------------------------------- reference --

func (s *Service) Uoms(ctx context.Context) (out []model.Uom, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListUoms(tx)
		return err
	})
	return
}

func (s *Service) Categories(ctx context.Context) (out []model.Category, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListCategories(tx)
		return err
	})
	return
}

// ---------------------------------------------------------------- POS scan --

// Scan resolves a barcode at a location for the POS.
func (s *Service) Scan(ctx context.Context, locationID uuid.UUID, barcode string) (out *model.ScanResult, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.ScanTx(ctx, tx, locationID, barcode)
		return err
	})
	return
}

// ScanTx is the transaction-aware form used by other modules (pricing, sales)
// so the lookup happens in their transaction. It satisfies
// pricing/service.VariantFinder.
func (s *Service) ScanTx(ctx context.Context, tx *gorm.DB, locationID uuid.UUID, barcode string) (*model.ScanResult, error) {
	if err := authz.RequireLocation(ctx, locationID); err != nil {
		return nil, err
	}
	r, err := s.repo.ScanBarcode(tx, locationID, barcode)
	if err != nil {
		return nil, err
	}
	if !r.IsVisible || !r.IsRanged {
		return nil, apperror.NotFound("item at this location")
	}
	if !r.IsSellable {
		return nil, apperror.BusinessRule("item is not sellable at this location")
	}
	return r, nil
}

// -------------------------------------------------------------------- sync --

func (s *Service) ProductChanges(ctx context.Context, since int64, limit int) (*model.ChangesResponse[model.Product], error) {
	return changes(ctx, s.db, since, limit, s.repo.ProductChanges, func(p model.Product) int64 { return p.ChangeSeq })
}

func (s *Service) VariantChanges(ctx context.Context, since int64, limit int) (*model.ChangesResponse[model.Variant], error) {
	return changes(ctx, s.db, since, limit, s.repo.VariantChanges, func(v model.Variant) int64 { return v.ChangeSeq })
}

func (s *Service) BarcodeChanges(ctx context.Context, since int64, limit int) (*model.ChangesResponse[model.Barcode], error) {
	return changes(ctx, s.db, since, limit, s.repo.BarcodeChanges, func(b model.Barcode) int64 { return b.ChangeSeq })
}

// changes is the generic change_seq feed: fetch limit+1 rows after the cursor.
func changes[T any](ctx context.Context, db *database.DB, since int64, limit int,
	fetch func(*gorm.DB, int64, int) ([]T, error), seq func(T) int64) (*model.ChangesResponse[T], error) {
	if limit <= 0 || limit > maxChanges {
		limit = maxChanges
	}
	var rows []T
	err := db.ReadTx(ctx, func(tx *gorm.DB) error {
		var err error
		rows, err = fetch(tx, since, limit+1)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := &model.ChangesResponse[T]{Items: rows, NextCursor: since, HasMore: len(rows) > limit}
	if out.HasMore {
		out.Items = rows[:limit]
	}
	if out.Items == nil {
		out.Items = []T{}
	}
	if n := len(out.Items); n > 0 {
		out.NextCursor = seq(out.Items[n-1])
	}
	return out, nil
}

// ---------------------------------------------------------------- helpers --

// applyItemDefaults picks an inventory_mode consistent with product_type when
// the client omits it, so the schema's CHECKs pass for the common cases.
func applyItemDefaults(in *model.CreateProductRequest) {
	if in.ProductType == "" {
		in.ProductType = "standard"
	}
	if in.TrackingMode == "" {
		in.TrackingMode = "none"
	}
	if in.InventoryMode == "" {
		switch in.ProductType {
		case "service", "fee", "gift_card", "deposit":
			in.InventoryMode = "none"
		case "bundle":
			in.InventoryMode = "components"
		case "recipe":
			in.InventoryMode = "recipe"
		default:
			in.InventoryMode = "stocked"
		}
	}
}

func validateVariants(vs []model.CreateVariantRequest) error {
	defaults := 0
	seen := map[string]bool{}
	for _, v := range vs {
		if v.IsDefault {
			defaults++
		}
		if seen[v.SKU] {
			return apperror.BadRequest("duplicate sku in request: " + v.SKU)
		}
		seen[v.SKU] = true
	}
	if defaults > 1 {
		return apperror.BadRequest("only one variant can be the default")
	}
	return nil
}
