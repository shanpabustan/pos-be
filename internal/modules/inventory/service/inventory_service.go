// Package service: inventory use cases. Business invariants (ledger, costs,
// negative stock, serial status, document state machines) live in the DB
// functions; this layer handles authorization, transactions and shaping.
package service

import (
	"context"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/inventory/model"
	"golang-template-v3.2/internal/modules/inventory/repository"
	"golang-template-v3.2/internal/modules/inventory/script"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/authz"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/sqlx"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const permAdjust = "inventory.adjust"

type Repository interface {
	ListBalances(tx *gorm.DB, f model.BalanceFilter, p pagination.Params) ([]model.Balance, error)
	ListMovements(tx *gorm.DB, f model.MovementFilter, p pagination.Params) ([]model.Movement, error)
	ListReasonCodes(tx *gorm.DB) ([]model.ReasonCode, error)
	InsertReasonCode(tx *gorm.DB, in model.CreateReasonCodeRequest) (*model.ReasonCode, error)
	ListLots(tx *gorm.DB, variantID uuid.UUID) ([]model.Lot, error)
	InsertLot(tx *gorm.DB, in model.CreateLotRequest) (*model.Lot, error)
	SetLotStatus(tx *gorm.DB, id uuid.UUID, in model.SetLotStatusRequest) (*model.Lot, error)
	ListSerials(tx *gorm.DB, f model.SerialFilter, p pagination.Params) ([]model.Serial, error)
	RegisterSerials(tx *gorm.DB, in model.RegisterSerialsRequest) ([]model.Serial, error)
	ListAdjustments(tx *gorm.DB, f model.DocFilter, p pagination.Params) ([]model.Adjustment, error)
	GetAdjustment(tx *gorm.DB, id uuid.UUID) (*model.Adjustment, error)
	CreateAdjustment(tx *gorm.DB, in model.CreateAdjustmentRequest) (uuid.UUID, error)
	Call(tx *gorm.DB, sql string, args ...any) error
	ListTransfers(tx *gorm.DB, f model.DocFilter, p pagination.Params) ([]model.Transfer, error)
	GetTransfer(tx *gorm.DB, id uuid.UUID) (*model.Transfer, error)
	CreateTransfer(tx *gorm.DB, in model.CreateTransferRequest) (uuid.UUID, error)
	ListCounts(tx *gorm.DB, f model.DocFilter, p pagination.Params) ([]model.Count, error)
	GetCount(tx *gorm.DB, id uuid.UUID) (*model.Count, error)
	CreateCount(tx *gorm.DB, in model.CreateCountRequest) (uuid.UUID, error)
	EnterCount(tx *gorm.DB, countID uuid.UUID, e model.CountEntry) error
	ListReservations(tx *gorm.DB, f model.ReservationFilter, p pagination.Params) ([]model.Reservation, error)
	Reserve(tx *gorm.DB, in model.ReserveRequest) (*model.Reservation, error)
	Release(tx *gorm.DB, id uuid.UUID, status string) (*model.Reservation, error)
	ListRules(tx *gorm.DB, f model.RuleFilter, p pagination.Params) ([]model.ReplenishmentRule, error)
	UpsertRule(tx *gorm.DB, in model.UpsertRuleRequest) (*model.ReplenishmentRule, error)
	ReplenishmentStatus(tx *gorm.DB, locationID uuid.UUID) ([]model.ReplenishmentStatus, error)
	ExpiringLots(tx *gorm.DB, q model.ExpiringQuery, p pagination.Params) ([]model.ExpiringLot, error)
}

type Service struct {
	db   *database.DB
	repo Repository
}

func New(db *database.DB, repo Repository) *Service { return &Service{db: db, repo: repo} }

// ----------------------------------------------------------------- stock --

func (s *Service) Balances(ctx context.Context, f model.BalanceFilter, p pagination.Params) ([]model.Balance, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Balance, error) { return s.repo.ListBalances(tx, f, p) })
}

func (s *Service) Movements(ctx context.Context, f model.MovementFilter, p pagination.Params) ([]model.Movement, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Movement, error) { return s.repo.ListMovements(tx, f, p) })
}

// ------------------------------------------------------------ master data --

func (s *Service) ReasonCodes(ctx context.Context) ([]model.ReasonCode, error) {
	out, err := database.Read(ctx, s.db, s.repo.ListReasonCodes)
	return sqlx.OrEmpty(out), err
}

func (s *Service) CreateReasonCode(ctx context.Context, in model.CreateReasonCodeRequest) (out *model.ReasonCode, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.InsertReasonCode(tx, in)
		return err
	})
	return
}

func (s *Service) Lots(ctx context.Context, f model.LotFilter) ([]model.Lot, error) {
	out, err := database.Read(ctx, s.db, func(tx *gorm.DB) ([]model.Lot, error) { return s.repo.ListLots(tx, f.VariantID) })
	return sqlx.OrEmpty(out), err
}

func (s *Service) CreateLot(ctx context.Context, in model.CreateLotRequest) (out *model.Lot, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.InsertLot(tx, in)
		return err
	})
	return
}

// SetLotStatus quarantines / recalls / releases a lot (FEFO skips non-active lots).
func (s *Service) SetLotStatus(ctx context.Context, id uuid.UUID, in model.SetLotStatusRequest) (out *model.Lot, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.SetLotStatus(tx, id, in)
		return err
	})
	return
}

func (s *Service) Serials(ctx context.Context, f model.SerialFilter, p pagination.Params) ([]model.Serial, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Serial, error) { return s.repo.ListSerials(tx, f, p) })
}

func (s *Service) RegisterSerials(ctx context.Context, in model.RegisterSerialsRequest) (out []model.Serial, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.RegisterSerials(tx, in)
		return err
	})
	return
}

// ------------------------------------------------------------ adjustments --

func (s *Service) Adjustments(ctx context.Context, f model.DocFilter, p pagination.Params) ([]model.Adjustment, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Adjustment, error) { return s.repo.ListAdjustments(tx, f, p) })
}

func (s *Service) Adjustment(ctx context.Context, id uuid.UUID) (*model.Adjustment, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.Adjustment, error) { return s.repo.GetAdjustment(tx, id) })
}

func (s *Service) CreateAdjustment(ctx context.Context, in model.CreateAdjustmentRequest) (out *model.Adjustment, err error) {
	if err := authz.RequireLocation(ctx, in.LocationID); err != nil {
		return nil, err
	}
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		id, err := s.repo.CreateAdjustment(tx, in)
		if err != nil {
			return err
		}
		if in.Post {
			if err := s.repo.Call(tx, script.PostAdjustment, id); err != nil {
				return err
			}
		}
		out, err = s.repo.GetAdjustment(tx, id)
		return err
	})
	return
}

func (s *Service) PostAdjustment(ctx context.Context, id uuid.UUID, _ struct{}) (*model.Adjustment, error) {
	return s.adjustmentAction(ctx, id, script.PostAdjustment, id)
}

func (s *Service) ReverseAdjustment(ctx context.Context, id uuid.UUID, in model.ReverseRequest) (*model.Adjustment, error) {
	return s.adjustmentAction(ctx, id, script.ReverseAdjustment, id, in.Reason)
}

func (s *Service) adjustmentAction(ctx context.Context, id uuid.UUID, sql string, args ...any) (out *model.Adjustment, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		if err := s.repo.Call(tx, sql, args...); err != nil {
			return err
		}
		out, err = s.repo.GetAdjustment(tx, id)
		return err
	})
	return
}

// -------------------------------------------------------------- transfers --

func (s *Service) Transfers(ctx context.Context, f model.DocFilter, p pagination.Params) ([]model.Transfer, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Transfer, error) { return s.repo.ListTransfers(tx, f, p) })
}

func (s *Service) Transfer(ctx context.Context, id uuid.UUID) (*model.Transfer, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.Transfer, error) { return s.repo.GetTransfer(tx, id) })
}

// CreateTransfer needs scope at the source (the shipper creates it).
func (s *Service) CreateTransfer(ctx context.Context, in model.CreateTransferRequest) (out *model.Transfer, err error) {
	if in.SourceLocationID == in.DestLocationID {
		return nil, apperror.BadRequest("source and destination must differ")
	}
	if err := authz.RequireLocation(ctx, in.SourceLocationID); err != nil {
		return nil, err
	}
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		id, err := s.repo.CreateTransfer(tx, in)
		if err != nil {
			return err
		}
		out, err = s.repo.GetTransfer(tx, id)
		return err
	})
	return
}

func (s *Service) ShipTransfer(ctx context.Context, id uuid.UUID, in model.ShipRequest) (*model.Transfer, error) {
	lines, err := repository.LinesJSON(in.Lines)
	if err != nil {
		return nil, err
	}
	return s.transferAction(ctx, id, func(t *model.Transfer) uuid.UUID { return t.SourceLocationID }, script.ShipTransfer, id, lines)
}

func (s *Service) ReceiveTransfer(ctx context.Context, id uuid.UUID, in model.ReceiveRequest) (*model.Transfer, error) {
	lines, err := repository.LinesJSON(in.Lines)
	if err != nil {
		return nil, err
	}
	return s.transferAction(ctx, id, func(t *model.Transfer) uuid.UUID { return t.DestLocationID }, script.ReceiveTransfer, id, lines, in.Close)
}

func (s *Service) CancelTransfer(ctx context.Context, id uuid.UUID, _ struct{}) (*model.Transfer, error) {
	return s.transferAction(ctx, id, func(t *model.Transfer) uuid.UUID { return t.SourceLocationID }, script.CancelTransfer, id)
}

// transferAction checks scope at the acting side (source ships, destination receives).
func (s *Service) transferAction(ctx context.Context, id uuid.UUID, side func(*model.Transfer) uuid.UUID, sql string, args ...any) (out *model.Transfer, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		cur, err := s.repo.GetTransfer(tx, id)
		if err != nil {
			return err
		}
		if err := authz.RequireLocation(ctx, side(cur)); err != nil {
			return err
		}
		if err := s.repo.Call(tx, sql, args...); err != nil {
			return err
		}
		out, err = s.repo.GetTransfer(tx, id)
		return err
	})
	return
}

// ----------------------------------------------------------------- counts --

func (s *Service) Counts(ctx context.Context, f model.DocFilter, p pagination.Params) ([]model.Count, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Count, error) { return s.repo.ListCounts(tx, f, p) })
}

func (s *Service) Count(ctx context.Context, id uuid.UUID) (*model.Count, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.Count, error) { return s.repo.GetCount(tx, id) })
}

func (s *Service) CreateCount(ctx context.Context, in model.CreateCountRequest) (out *model.Count, err error) {
	if err := authz.RequireLocation(ctx, in.LocationID); err != nil {
		return nil, err
	}
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		id, err := s.repo.CreateCount(tx, in)
		if err != nil {
			return err
		}
		out, err = s.repo.GetCount(tx, id)
		return err
	})
	return
}

func (s *Service) EnterCounts(ctx context.Context, id uuid.UUID, in model.EnterCountsRequest) (out *model.Count, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		cur, err := s.repo.GetCount(tx, id)
		if err != nil {
			return err
		}
		if cur.Status != "draft" && cur.Status != "counting" {
			return apperror.BusinessRule("count is " + cur.Status + "; counts can only be entered while draft or counting")
		}
		for _, e := range in.Entries {
			if err := s.repo.EnterCount(tx, id, e); err != nil {
				return err
			}
		}
		out, err = s.repo.GetCount(tx, id)
		return err
	})
	return
}

func (s *Service) StartCount(ctx context.Context, id uuid.UUID, _ struct{}) (*model.Count, error) {
	return s.countAction(ctx, id, script.StartCount)
}
func (s *Service) SubmitCount(ctx context.Context, id uuid.UUID, _ struct{}) (*model.Count, error) {
	return s.countAction(ctx, id, script.SubmitCount)
}
func (s *Service) PostCount(ctx context.Context, id uuid.UUID, _ struct{}) (*model.Count, error) {
	return s.countAction(ctx, id, script.PostCount)
}
func (s *Service) CancelCount(ctx context.Context, id uuid.UUID, _ struct{}) (*model.Count, error) {
	return s.countAction(ctx, id, script.CancelCount)
}

func (s *Service) countAction(ctx context.Context, id uuid.UUID, sql string) (out *model.Count, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		cur, err := s.repo.GetCount(tx, id)
		if err != nil {
			return err
		}
		if err := authz.RequireLocation(ctx, cur.LocationID); err != nil {
			return err
		}
		if err := s.repo.Call(tx, sql, id); err != nil {
			return err
		}
		out, err = s.repo.GetCount(tx, id)
		return err
	})
	return
}

// ----------------------------------------------------------- reservations --

func (s *Service) Reservations(ctx context.Context, f model.ReservationFilter, p pagination.Params) ([]model.Reservation, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Reservation, error) { return s.repo.ListReservations(tx, f, p) })
}

func (s *Service) Reserve(ctx context.Context, in model.ReserveRequest) (out *model.Reservation, err error) {
	if err := authz.RequireLocation(ctx, in.LocationID); err != nil {
		return nil, err
	}
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.Reserve(tx, in)
		return err
	})
	return
}

func (s *Service) Release(ctx context.Context, id uuid.UUID, in model.ReleaseRequest) (out *model.Reservation, err error) {
	status := in.Status
	if status == "" {
		status = "released"
	}
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.Release(tx, id, status)
		return err
	})
	return
}

// ReserveTx / ReleaseTx let other modules (e-commerce, F&B tabs) hold stock
// inside their own transaction.
func (s *Service) ReserveTx(tx *gorm.DB, in model.ReserveRequest) (*model.Reservation, error) {
	return s.repo.Reserve(tx, in)
}

func (s *Service) ReleaseTx(tx *gorm.DB, id uuid.UUID, status string) (*model.Reservation, error) {
	return s.repo.Release(tx, id, status)
}

// ---------------------------------------------------------- replenishment --

func (s *Service) Rules(ctx context.Context, f model.RuleFilter, p pagination.Params) ([]model.ReplenishmentRule, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.ReplenishmentRule, error) { return s.repo.ListRules(tx, f, p) })
}

func (s *Service) UpsertRule(ctx context.Context, in model.UpsertRuleRequest) (out *model.ReplenishmentRule, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		if err := authz.RequireAt(ctx, tx, permAdjust, in.OrgUnitID); err != nil {
			return err
		}
		out, err = s.repo.UpsertRule(tx, in)
		return err
	})
	return
}

func (s *Service) ReplenishmentStatus(ctx context.Context, q model.LocationQuery) ([]model.ReplenishmentStatus, error) {
	if err := authz.RequireLocation(ctx, q.LocationID); err != nil {
		return nil, err
	}
	out, err := database.Read(ctx, s.db, func(tx *gorm.DB) ([]model.ReplenishmentStatus, error) {
		return s.repo.ReplenishmentStatus(tx, q.LocationID)
	})
	return sqlx.OrEmpty(out), err
}

func (s *Service) ExpiringLots(ctx context.Context, q model.ExpiringQuery, p pagination.Params) ([]model.ExpiringLot, pagination.Meta, error) {
	if q.Days == 0 {
		q.Days = 30
	}
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.ExpiringLot, error) { return s.repo.ExpiringLots(tx, q, p) })
}
