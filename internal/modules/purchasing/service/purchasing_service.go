// Package service: purchasing use cases. Document state machines, on-order
// maintenance, lots/serials and landed cost live in the purchasing.* DB
// functions; this layer handles scope, approval policy and transactions.
package service

import (
	"context"
	"time"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/purchasing/model"
	"golang-template-v3.2/internal/modules/purchasing/script"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/authz"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/reqctx"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Repository interface {
	ListSuppliers(tx *gorm.DB, f model.SupplierFilter, p pagination.Params) ([]model.Supplier, error)
	GetSupplier(tx *gorm.DB, id uuid.UUID) (*model.Supplier, error)
	InsertSupplier(tx *gorm.DB, in model.CreateSupplierRequest) (*model.Supplier, error)
	UpdateSupplier(tx *gorm.DB, id uuid.UUID, in model.UpdateSupplierRequest) (*model.Supplier, error)
	ListSupplierItems(tx *gorm.DB, f model.SupplierItemFilter, p pagination.Params) ([]model.SupplierItem, error)
	SetSupplierItem(tx *gorm.DB, in model.SetSupplierItemRequest, from time.Time) (*model.SupplierItem, error)
	ListPOs(tx *gorm.DB, f model.POFilter, p pagination.Params) ([]model.PurchaseOrder, error)
	GetPO(tx *gorm.DB, id uuid.UUID) (*model.PurchaseOrder, error)
	CreatePO(tx *gorm.DB, in model.CreatePORequest) (uuid.UUID, error)
	Call(tx *gorm.DB, sql string, args ...any) error
	ApprovalThreshold(tx *gorm.DB) (*decimal.Decimal, error)
	ListReceipts(tx *gorm.DB, f model.POFilter, p pagination.Params) ([]model.GoodsReceipt, error)
	GetReceipt(tx *gorm.DB, id uuid.UUID) (*model.GoodsReceipt, error)
	CreateReceipt(tx *gorm.DB, in model.CreateReceiptRequest) (uuid.UUID, error)
	GetSupplierReturn(tx *gorm.DB, id uuid.UUID) (*model.SupplierReturn, error)
	CreateSupplierReturn(tx *gorm.DB, in model.CreateSupplierReturnRequest) (uuid.UUID, error)
	SuggestOrders(tx *gorm.DB, locationID uuid.UUID) (*model.SuggestResult, error)
	ListIntercompany(tx *gorm.DB, f model.ICFilter, p pagination.Params) ([]model.IntercompanyDoc, error)
	RoyaltyBasis(tx *gorm.DB, f model.RoyaltyFilter, p pagination.Params) ([]model.RoyaltyBasis, error)
}

type Service struct {
	db   *database.DB
	repo Repository
}

func New(db *database.DB, repo Repository) *Service { return &Service{db: db, repo: repo} }

// --------------------------------------------------------------- suppliers --

func (s *Service) Suppliers(ctx context.Context, f model.SupplierFilter, p pagination.Params) ([]model.Supplier, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Supplier, error) { return s.repo.ListSuppliers(tx, f, p) })
}

func (s *Service) Supplier(ctx context.Context, id uuid.UUID) (*model.Supplier, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.Supplier, error) { return s.repo.GetSupplier(tx, id) })
}

func (s *Service) CreateSupplier(ctx context.Context, in model.CreateSupplierRequest) (*model.Supplier, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Supplier, error) {
		if err := authz.RequireAt(ctx, tx, "purchasing.manage", in.OwnerOrgUnitID); err != nil {
			return nil, err
		}
		return s.repo.InsertSupplier(tx, in)
	})
}

func (s *Service) UpdateSupplier(ctx context.Context, id uuid.UUID, in model.UpdateSupplierRequest) (*model.Supplier, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Supplier, error) { return s.repo.UpdateSupplier(tx, id, in) })
}

func (s *Service) SupplierItems(ctx context.Context, f model.SupplierItemFilter, p pagination.Params) ([]model.SupplierItem, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.SupplierItem, error) { return s.repo.ListSupplierItems(tx, f, p) })
}

func (s *Service) SetSupplierItem(ctx context.Context, in model.SetSupplierItemRequest) (*model.SupplierItem, error) {
	from := time.Now().UTC()
	if in.ValidFrom != nil {
		from = in.ValidFrom.UTC()
	}
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.SupplierItem, error) { return s.repo.SetSupplierItem(tx, in, from) })
}

// ---------------------------------------------------------- purchase orders --

func (s *Service) POs(ctx context.Context, f model.POFilter, p pagination.Params) ([]model.PurchaseOrder, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.PurchaseOrder, error) { return s.repo.ListPOs(tx, f, p) })
}

func (s *Service) PO(ctx context.Context, id uuid.UUID) (*model.PurchaseOrder, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.PurchaseOrder, error) { return s.repo.GetPO(tx, id) })
}

func (s *Service) CreatePO(ctx context.Context, in model.CreatePORequest) (*model.PurchaseOrder, error) {
	if err := authz.RequireLocation(ctx, in.ShipToLocationID); err != nil {
		return nil, err
	}
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.PurchaseOrder, error) {
		id, err := s.repo.CreatePO(tx, in)
		if err != nil {
			return nil, err
		}
		return s.repo.GetPO(tx, id)
	})
}

// TransitionPO: submit | approve | send | cancel | close.
// Approving a PO above the tenant's purchasing.approval_threshold (or any PO
// when no threshold is set) needs purchasing.approve.
func (s *Service) TransitionPO(action string) func(context.Context, uuid.UUID, struct{}) (*model.PurchaseOrder, error) {
	return func(ctx context.Context, id uuid.UUID, _ struct{}) (*model.PurchaseOrder, error) {
		return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.PurchaseOrder, error) {
			po, err := s.repo.GetPO(tx, id)
			if err != nil {
				return nil, err
			}
			if err := authz.RequireLocation(ctx, po.ShipToLocationID); err != nil {
				return nil, err
			}
			if action == "approve" && !reqctx.From(ctx).Can("purchasing.approve") {
				limit, err := s.repo.ApprovalThreshold(tx)
				if err != nil {
					return nil, err
				}
				total := decimal.Zero
				for _, l := range po.Lines {
					total = total.Add(l.QtyOrdered.Mul(l.UnitCost))
				}
				if limit == nil || total.GreaterThan(*limit) {
					return nil, apperror.Forbidden("approving this purchase order needs permission 'purchasing.approve'")
				}
			}
			if err := s.repo.Call(tx, script.POTransition, id, action); err != nil {
				return nil, err
			}
			return s.repo.GetPO(tx, id)
		})
	}
}

// ----------------------------------------------------------- goods receipts --

func (s *Service) Receipts(ctx context.Context, f model.POFilter, p pagination.Params) ([]model.GoodsReceipt, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.GoodsReceipt, error) { return s.repo.ListReceipts(tx, f, p) })
}

func (s *Service) Receipt(ctx context.Context, id uuid.UUID) (*model.GoodsReceipt, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.GoodsReceipt, error) { return s.repo.GetReceipt(tx, id) })
}

func (s *Service) CreateReceipt(ctx context.Context, in model.CreateReceiptRequest) (*model.GoodsReceipt, error) {
	if err := authz.RequireLocation(ctx, in.LocationID); err != nil {
		return nil, err
	}
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.GoodsReceipt, error) {
		id, err := s.repo.CreateReceipt(tx, in)
		if err != nil {
			return nil, err
		}
		if in.Post {
			if err := s.repo.Call(tx, script.PostReceipt, id); err != nil {
				return nil, err
			}
		}
		return s.repo.GetReceipt(tx, id)
	})
}

func (s *Service) PostReceipt(ctx context.Context, id uuid.UUID, _ struct{}) (*model.GoodsReceipt, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.GoodsReceipt, error) {
		r, err := s.repo.GetReceipt(tx, id)
		if err != nil {
			return nil, err
		}
		if err := authz.RequireLocation(ctx, r.LocationID); err != nil {
			return nil, err
		}
		if err := s.repo.Call(tx, script.PostReceipt, id); err != nil {
			return nil, err
		}
		return s.repo.GetReceipt(tx, id)
	})
}

// --------------------------------------------------------- supplier returns --

func (s *Service) SupplierReturn(ctx context.Context, id uuid.UUID) (*model.SupplierReturn, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.SupplierReturn, error) { return s.repo.GetSupplierReturn(tx, id) })
}

func (s *Service) CreateSupplierReturn(ctx context.Context, in model.CreateSupplierReturnRequest) (*model.SupplierReturn, error) {
	if err := authz.RequireLocation(ctx, in.LocationID); err != nil {
		return nil, err
	}
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.SupplierReturn, error) {
		id, err := s.repo.CreateSupplierReturn(tx, in)
		if err != nil {
			return nil, err
		}
		if in.Post {
			if err := s.repo.Call(tx, script.PostSupplierReturn, id); err != nil {
				return nil, err
			}
		}
		return s.repo.GetSupplierReturn(tx, id)
	})
}

func (s *Service) PostSupplierReturn(ctx context.Context, id uuid.UUID, _ struct{}) (*model.SupplierReturn, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.SupplierReturn, error) {
		r, err := s.repo.GetSupplierReturn(tx, id)
		if err != nil {
			return nil, err
		}
		if err := authz.RequireLocation(ctx, r.LocationID); err != nil {
			return nil, err
		}
		if err := s.repo.Call(tx, script.PostSupplierReturn, id); err != nil {
			return nil, err
		}
		return s.repo.GetSupplierReturn(tx, id)
	})
}

// ------------------------------------------------------------------- other --

// SuggestOrders creates draft POs / transfers for everything below its
// reorder point at a location.
func (s *Service) SuggestOrders(ctx context.Context, in model.SuggestRequest) (*model.SuggestResult, error) {
	if err := authz.RequireLocation(ctx, in.LocationID); err != nil {
		return nil, err
	}
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.SuggestResult, error) { return s.repo.SuggestOrders(tx, in.LocationID) })
}

func (s *Service) Intercompany(ctx context.Context, f model.ICFilter, p pagination.Params) ([]model.IntercompanyDoc, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.IntercompanyDoc, error) { return s.repo.ListIntercompany(tx, f, p) })
}

func (s *Service) RoyaltyBasis(ctx context.Context, f model.RoyaltyFilter, p pagination.Params) ([]model.RoyaltyBasis, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.RoyaltyBasis, error) { return s.repo.RoyaltyBasis(tx, f, p) })
}
