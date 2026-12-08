package service

import (
	"context"
	"strconv"
	"time"

	"golang-template-v3.2/internal/database"
	catalogmodel "golang-template-v3.2/internal/modules/catalog/model"
	"golang-template-v3.2/internal/modules/pricing/model"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/authz"
	"golang-template-v3.2/internal/shared/pagination"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const permManage = "pricing.manage"

type Repository interface {
	ListPriceLists(tx *gorm.DB, status *string) ([]model.PriceList, error)
	GetPriceList(tx *gorm.DB, id uuid.UUID) (*model.PriceList, error)
	InsertPriceList(tx *gorm.DB, in model.CreatePriceListRequest) (*model.PriceList, error)
	ListAssignments(tx *gorm.DB, priceListID uuid.UUID) ([]model.Assignment, error)
	InsertAssignment(tx *gorm.DB, priceListID uuid.UUID, in model.CreateAssignmentRequest) (*model.Assignment, error)
	ListItems(tx *gorm.DB, priceListID uuid.UUID, variantID *uuid.UUID, currentOnly bool, p pagination.Params) ([]model.PriceItem, error)
	LockPriceList(tx *gorm.DB, id uuid.UUID) error
	ClosePriceItem(tx *gorm.DB, priceListID, variantID, uomID uuid.UUID, minQty decimal.Decimal, at time.Time) error
	InsertPriceItem(tx *gorm.DB, priceListID, variantID, uomID uuid.UUID, minQty, price decimal.Decimal, from time.Time) (*model.PriceItem, error)
	ResolvePrice(tx *gorm.DB, locationID, variantID, uomID uuid.UUID, qty decimal.Decimal, channel string,
		customerGroupID *uuid.UUID, currency *string, at time.Time) (*model.ResolvedPrice, error)
	ListDiscountTypes(tx *gorm.DB) ([]model.DiscountType, error)
	ListPromotions(tx *gorm.DB, activeOnly bool) ([]model.Promotion, error)
}

// VariantFinder is what pricing needs from the catalog module. It is declared
// HERE (by the consumer) and satisfied by catalog/service.Service, so pricing
// never imports catalog's repository or SQL.
type VariantFinder interface {
	ScanTx(ctx context.Context, tx *gorm.DB, locationID uuid.UUID, barcode string) (*catalogmodel.ScanResult, error)
}

type Service struct {
	db       *database.DB
	repo     Repository
	variants VariantFinder
}

func New(db *database.DB, repo Repository, variants VariantFinder) *Service {
	return &Service{db: db, repo: repo, variants: variants}
}

// ------------------------------------------------------------ price lists --

func (s *Service) ListPriceLists(ctx context.Context, status *string) (out []model.PriceList, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListPriceLists(tx, status)
		return err
	})
	if out == nil {
		out = []model.PriceList{}
	}
	return
}

func (s *Service) GetPriceList(ctx context.Context, id uuid.UUID) (out *model.PriceList, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.GetPriceList(tx, id)
		return err
	})
	return
}

func (s *Service) CreatePriceList(ctx context.Context, in model.CreatePriceListRequest) (out *model.PriceList, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		if err := authz.RequireAt(ctx, tx, permManage, in.OwnerOrgUnitID); err != nil {
			return err
		}
		out, err = s.repo.InsertPriceList(tx, in)
		return err
	})
	return
}

func (s *Service) ListAssignments(ctx context.Context, priceListID uuid.UUID) (out []model.Assignment, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListAssignments(tx, priceListID)
		return err
	})
	if out == nil {
		out = []model.Assignment{}
	}
	return
}

// Assign makes a list apply at an org node and everything below it.
func (s *Service) Assign(ctx context.Context, priceListID uuid.UUID, in model.CreateAssignmentRequest) (out *model.Assignment, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		if err := authz.RequireAt(ctx, tx, permManage, in.OrgUnitID); err != nil {
			return err
		}
		out, err = s.repo.InsertAssignment(tx, priceListID, in)
		return err
	})
	return
}

// ------------------------------------------------------------- price items --

func (s *Service) ListItems(ctx context.Context, priceListID uuid.UUID, variantID *uuid.UUID, currentOnly bool, p pagination.Params) ([]model.PriceItem, pagination.Meta, error) {
	var rows []model.PriceItem
	err := s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		var err error
		rows, err = s.repo.ListItems(tx, priceListID, variantID, currentOnly, p)
		return err
	})
	if err != nil {
		return nil, pagination.Meta{}, err
	}
	items, meta := pagination.Trim(rows, p)
	return items, meta, nil
}

// SetPrice closes the open row and inserts the new one (dated master data:
// history is kept; the EXCLUDE constraint rejects overlaps with 409).
func (s *Service) SetPrice(ctx context.Context, priceListID uuid.UUID, in model.SetPriceRequest) (out *model.PriceItem, err error) {
	from := time.Now().UTC()
	if in.ValidFrom != nil {
		from = in.ValidFrom.UTC()
	}
	minQty := decimal.NewFromInt(1)
	if in.MinQty != nil {
		if !in.MinQty.IsPositive() {
			return nil, apperror.BadRequest("min_qty must be greater than zero")
		}
		minQty = *in.MinQty
	}

	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		pl, err := s.repo.GetPriceList(tx, priceListID)
		if err != nil {
			return err
		}
		if err := authz.RequireAt(ctx, tx, permManage, pl.OwnerOrgUnitID); err != nil {
			return err
		}
		if err := s.repo.LockPriceList(tx, priceListID); err != nil {
			return err
		}
		if err := s.repo.ClosePriceItem(tx, priceListID, in.VariantID, in.UomID, minQty, from); err != nil {
			return err
		}
		out, err = s.repo.InsertPriceItem(tx, priceListID, in.VariantID, in.UomID, minQty, in.Price, from)
		return err
	})
	return
}

// ------------------------------------------------------------- resolution --

func (s *Service) Resolve(ctx context.Context, q model.ResolveQuery) (out *model.ResolvedPrice, err error) {
	if err := authz.RequireLocation(ctx, q.LocationID); err != nil {
		return nil, err
	}
	qty := decimal.NewFromInt(1)
	if q.Qty != "" {
		if qty, err = decimal.NewFromString(q.Qty); err != nil || !qty.IsPositive() {
			return nil, apperror.BadRequest("qty must be a positive number")
		}
	}
	at := time.Now().UTC()
	if q.At != nil {
		at = *q.At
	}
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ResolvePrice(tx, q.LocationID, q.VariantID, q.UomID, qty,
			channelOr(q.Channel), q.CustomerGroupID, strOrNil(q.Currency), at)
		return err
	})
	return
}

// Quote prices a basket at a location in ONE read transaction. It shows the
// cross-module pattern: catalog lookups run through VariantFinder inside
// pricing's transaction.
func (s *Service) Quote(ctx context.Context, in model.QuoteRequest) (*model.QuoteResponse, error) {
	if err := authz.RequireLocation(ctx, in.LocationID); err != nil {
		return nil, err
	}
	out := &model.QuoteResponse{LocationID: in.LocationID, Lines: make([]model.QuoteLine, 0, len(in.Lines)), Subtotal: decimal.Zero}
	now := time.Now().UTC()

	err := s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		for i, l := range in.Lines {
			line := model.QuoteLine{LineNo: i + 1, Qty: l.Qty}
			if l.Barcode != "" {
				item, err := s.variants.ScanTx(ctx, tx, in.LocationID, l.Barcode)
				if err != nil {
					return lineErr(i, err)
				}
				line.VariantID, line.UomID, line.SKU, line.Name = item.VariantID, item.UomID, item.SKU, item.DisplayName
			} else {
				line.VariantID, line.UomID = *l.VariantID, *l.UomID
			}

			p, err := s.repo.ResolvePrice(tx, in.LocationID, line.VariantID, line.UomID, l.Qty,
				channelOr(in.Channel), in.CustomerGroupID, nil, now)
			if err != nil {
				return lineErr(i, err)
			}
			if out.CurrencyCode == "" {
				out.CurrencyCode = p.CurrencyCode
			}
			line.UnitPrice = p.UnitPrice
			line.LineTotal = p.UnitPrice.Mul(l.Qty).Round(4)
			line.PricesIncludeTax = p.PricesIncludeTax
			line.PriceListID, line.PriceListItemID = p.PriceListID, p.PriceListItemID
			out.Subtotal = out.Subtotal.Add(line.LineTotal)
			out.Lines = append(out.Lines, line)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// lineErr prefixes client-facing errors with the basket line number.
func lineErr(i int, err error) error {
	if ae, ok := apperror.As(err); ok {
		cp := *ae
		cp.Message = "line " + strconv.Itoa(i+1) + ": " + ae.Message
		return &cp
	}
	return err
}

func channelOr(c string) string {
	if c == "" {
		return "pos"
	}
	return c
}

func strOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ------------------------------------------------- discounts / promotions --

func (s *Service) DiscountTypes(ctx context.Context) ([]model.DiscountType, error) {
	out, err := database.Read(ctx, s.db, s.repo.ListDiscountTypes)
	if out == nil {
		out = []model.DiscountType{}
	}
	return out, err
}

func (s *Service) Promotions(ctx context.Context, f model.PromotionFilter) ([]model.Promotion, error) {
	out, err := database.Read(ctx, s.db, func(tx *gorm.DB) ([]model.Promotion, error) { return s.repo.ListPromotions(tx, f.ActiveOnly) })
	if out == nil {
		out = []model.Promotion{}
	}
	return out, err
}
