// Package service: POS use cases. Pricing, tax, stock, cash, numbering and
// fiscal rules are enforced in sales.post_sale & co.; this layer adds what
// only the API knows: who is calling, their scope and their permissions.
package service

import (
	"context"
	"encoding/json"
	"fmt"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/sales/model"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/authz"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/reqctx"
	"golang-template-v3.2/internal/shared/sqlx"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository interface {
	ListTenders(tx *gorm.DB) ([]model.TenderType, error)
	EffectiveTenders(tx *gorm.DB, locationID uuid.UUID) ([]model.TenderType, error)
	InsertTender(tx *gorm.DB, in model.CreateTenderRequest) (*model.TenderType, error)
	SetLocationTender(tx *gorm.DB, in model.SetLocationTenderRequest) error
	TerminalLocation(tx *gorm.DB, terminalID uuid.UUID) (uuid.UUID, error)
	ListSessions(tx *gorm.DB, f model.SessionFilter, p pagination.Params) ([]model.CashSession, error)
	GetSession(tx *gorm.DB, id uuid.UUID) (*model.CashSession, error)
	OpenSession(tx *gorm.DB, in model.OpenSessionRequest) (uuid.UUID, error)
	CashOperation(tx *gorm.DB, id uuid.UUID, in model.CashOperationRequest) error
	CloseSession(tx *gorm.DB, id uuid.UUID, in model.CloseSessionRequest) error
	PostSale(tx *gorm.DB, payload []byte) (*model.SaleResult, error)
	PostReturn(tx *gorm.DB, payload []byte) (*model.ReturnResult, error)
	VoidSale(tx *gorm.DB, id uuid.UUID, businessDate, reason string) error
	SaleDate(tx *gorm.DB, id uuid.UUID) (string, error)
	ListSales(tx *gorm.DB, f model.SaleFilter, p pagination.Params) ([]model.Sale, error)
	GetSale(tx *gorm.DB, businessDate string, id uuid.UUID) (*model.Sale, error)
	GetReturn(tx *gorm.DB, id uuid.UUID) (*model.Return, error)
	ListReturns(tx *gorm.DB, saleID, locationID *uuid.UUID, p pagination.Params) ([]model.Return, error)
	SyncBatch(tx *gorm.DB, in model.SyncRequest) (*model.SyncBatch, error)
	CountCashiers(tx *gorm.DB, ids []string) (int, error)
	FiscalCounters(tx *gorm.DB, terminalID uuid.UUID) (*model.FiscalCounters, error)
	GenerateReading(tx *gorm.DB, kind string, terminalID uuid.UUID, businessDate string, sessionID *uuid.UUID) (*model.Reading, error)
	ListReadings(tx *gorm.DB, f model.ReadingFilter, p pagination.Params) ([]model.Reading, error)
}

type Service struct {
	db   *database.DB
	repo Repository
}

func New(db *database.DB, repo Repository) *Service { return &Service{db: db, repo: repo} }

// terminalInScope rejects terminals outside the caller's location scope.
func (s *Service) terminalInScope(ctx context.Context, tx *gorm.DB, terminalID uuid.UUID) error {
	loc, err := s.repo.TerminalLocation(tx, terminalID)
	if err != nil {
		return err
	}
	return authz.RequireLocation(ctx, loc)
}

// --------------------------------------------------------------- tenders --

func (s *Service) Tenders(ctx context.Context) ([]model.TenderType, error) {
	out, err := database.Read(ctx, s.db, s.repo.ListTenders)
	return sqlx.OrEmpty(out), err
}

func (s *Service) LocationTenders(ctx context.Context, locationID uuid.UUID) ([]model.TenderType, error) {
	out, err := database.Read(ctx, s.db, func(tx *gorm.DB) ([]model.TenderType, error) {
		return s.repo.EffectiveTenders(tx, locationID)
	})
	return sqlx.OrEmpty(out), err
}

func (s *Service) CreateTender(ctx context.Context, in model.CreateTenderRequest) (*model.TenderType, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.TenderType, error) { return s.repo.InsertTender(tx, in) })
}

func (s *Service) SetLocationTender(ctx context.Context, in model.SetLocationTenderRequest) (map[string]bool, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (map[string]bool, error) {
		if err := authz.RequireAt(ctx, tx, "sales.setup", in.OrgUnitID); err != nil {
			return nil, err
		}
		return map[string]bool{"is_enabled": in.IsEnabled}, s.repo.SetLocationTender(tx, in)
	})
}

// ---------------------------------------------------------- cash sessions --

func (s *Service) Sessions(ctx context.Context, f model.SessionFilter, p pagination.Params) ([]model.CashSession, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.CashSession, error) { return s.repo.ListSessions(tx, f, p) })
}

func (s *Service) Session(ctx context.Context, id uuid.UUID) (*model.CashSession, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.CashSession, error) { return s.repo.GetSession(tx, id) })
}

func (s *Service) OpenSession(ctx context.Context, in model.OpenSessionRequest) (*model.CashSession, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.CashSession, error) {
		if err := s.terminalInScope(ctx, tx, in.TerminalID); err != nil {
			return nil, err
		}
		id, err := s.repo.OpenSession(tx, in)
		if err != nil {
			return nil, err
		}
		return s.repo.GetSession(tx, id)
	})
}

func (s *Service) CashOperation(ctx context.Context, id uuid.UUID, in model.CashOperationRequest) (*model.CashSession, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.CashSession, error) {
		if err := s.repo.CashOperation(tx, id, in); err != nil {
			return nil, err
		}
		return s.repo.GetSession(tx, id)
	})
}

func (s *Service) CloseSession(ctx context.Context, id uuid.UUID, in model.CloseSessionRequest) (*model.CashSession, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.CashSession, error) {
		if err := s.repo.CloseSession(tx, id, in); err != nil {
			return nil, err
		}
		return s.repo.GetSession(tx, id)
	})
}

// ------------------------------------------------------------------ sales --

// PostSale is the online entry point (offline sales arrive through Sync).
func (s *Service) PostSale(ctx context.Context, in model.PostSaleRequest) (*model.SaleResult, error) {
	rc := reqctx.From(ctx)
	if !in.IsOffline && !rc.Can("sales.price_override") {
		for _, l := range in.Lines {
			if l.UnitPrice != nil {
				return nil, apperror.Forbidden("setting unit_price needs permission 'sales.price_override'")
			}
		}
	}
	if rc.Principal == reqctx.PrincipalUser {
		in.CashierMembershipID = &rc.MembershipID // never trust the client for who rang the sale
	}
	payload, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.SaleResult, error) {
		if in.TerminalID != nil {
			if err := s.terminalInScope(ctx, tx, *in.TerminalID); err != nil {
				return nil, err
			}
		} else if err := authz.RequireLocation(ctx, *in.LocationID); err != nil {
			return nil, err
		}
		return s.repo.PostSale(tx, payload)
	})
}

func (s *Service) Sales(ctx context.Context, f model.SaleFilter, p pagination.Params) ([]model.Sale, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Sale, error) { return s.repo.ListSales(tx, f, p) })
}

func (s *Service) Sale(ctx context.Context, id uuid.UUID) (*model.Sale, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.Sale, error) {
		bd, err := s.repo.SaleDate(tx, id)
		if err != nil {
			return nil, err
		}
		return s.repo.GetSale(tx, bd, id)
	})
}

func (s *Service) VoidSale(ctx context.Context, id uuid.UUID, in model.VoidRequest) (*model.Sale, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Sale, error) {
		bd, err := s.repo.SaleDate(tx, id)
		if err != nil {
			return nil, err
		}
		cur, err := s.repo.GetSale(tx, bd, id)
		if err != nil {
			return nil, err
		}
		if err := authz.RequireLocation(ctx, cur.LocationID); err != nil {
			return nil, err
		}
		if err := s.repo.VoidSale(tx, id, bd, in.Reason); err != nil {
			return nil, err
		}
		return s.repo.GetSale(tx, bd, id)
	})
}

// ----------------------------------------------------------------- returns --

func (s *Service) PostReturn(ctx context.Context, in model.PostReturnRequest) (*model.ReturnResult, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.ReturnResult, error) {
		if in.OriginalBusinessDate == "" {
			bd, err := s.repo.SaleDate(tx, in.OriginalSaleID)
			if err != nil {
				return nil, err
			}
			in.OriginalBusinessDate = bd
		}
		if in.TerminalID != nil {
			if err := s.terminalInScope(ctx, tx, *in.TerminalID); err != nil {
				return nil, err
			}
		}
		payload, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		return s.repo.PostReturn(tx, payload)
	})
}

type ReturnFilter struct {
	SaleID     *uuid.UUID `query:"sale_id"`
	LocationID *uuid.UUID `query:"location_id"`
}

func (s *Service) Returns(ctx context.Context, f ReturnFilter, p pagination.Params) ([]model.Return, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Return, error) {
		return s.repo.ListReturns(tx, f.SaleID, f.LocationID, p)
	})
}

func (s *Service) Return(ctx context.Context, id uuid.UUID) (*model.Return, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.Return, error) { return s.repo.GetReturn(tx, id) })
}

// -------------------------------------------------------- sync and fiscal --

// Sync uploads offline sales; each sale is accepted, a duplicate, or rejected
// on its own (see sales.sync_batch). Re-sending a batch returns the first result.
//
// Cashier attribution: a sale without cashier_membership_id is credited to the
// member who uploads it; a named cashier must be a (non-support) member of the
// tenant. Devices that sign staff in offline upload through POST /devices/sync.
func (s *Service) Sync(ctx context.Context, in model.SyncRequest) (*model.SyncBatch, error) {
	rc := reqctx.From(ctx)
	ids := make([]string, 0, len(in.Sales))
	for i, raw := range in.Sales {
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, apperror.BadRequest(fmt.Sprintf("sales[%d] is not a JSON object", i))
		}
		id, _ := m["cashier_membership_id"].(string)
		if id == "" {
			if rc.MembershipID != uuid.Nil {
				m["cashier_membership_id"] = rc.MembershipID.String()
				b, _ := json.Marshal(m)
				in.Sales[i] = b
			}
			continue
		}
		if _, err := uuid.Parse(id); err != nil {
			return nil, apperror.BadRequest(fmt.Sprintf("sales[%d].cashier_membership_id must be a UUID", i))
		}
		ids = append(ids, id)
	}
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.SyncBatch, error) {
		if err := s.terminalInScope(ctx, tx, in.TerminalID); err != nil {
			return nil, err
		}
		if len(ids) > 0 {
			n, err := s.repo.CountCashiers(tx, ids)
			if err != nil {
				return nil, err
			}
			if n != distinct(ids) {
				return nil, apperror.BusinessRule("an offline sale names a cashier who is not a member of this tenant")
			}
		}
		return s.repo.SyncBatch(tx, in)
	})
}

func distinct(ids []string) int {
	m := map[string]struct{}{}
	for _, id := range ids {
		m[id] = struct{}{}
	}
	return len(m)
}

func (s *Service) FiscalCounters(ctx context.Context, terminalID uuid.UUID) (*model.FiscalCounters, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.FiscalCounters, error) {
		if err := s.terminalInScope(ctx, tx, terminalID); err != nil {
			return nil, err
		}
		return s.repo.FiscalCounters(tx, terminalID)
	})
}

func (s *Service) ZReading(ctx context.Context, terminalID uuid.UUID, in model.ZReadingRequest) (*model.Reading, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Reading, error) {
		if err := s.terminalInScope(ctx, tx, terminalID); err != nil {
			return nil, err
		}
		return s.repo.GenerateReading(tx, "z", terminalID, in.BusinessDate, nil)
	})
}

func (s *Service) XReading(ctx context.Context, sessionID uuid.UUID, _ struct{}) (*model.Reading, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Reading, error) {
		sess, err := s.repo.GetSession(tx, sessionID)
		if err != nil {
			return nil, err
		}
		if err := authz.RequireLocation(ctx, sess.LocationID); err != nil {
			return nil, err
		}
		return s.repo.GenerateReading(tx, "x", sess.TerminalID, sess.BusinessDate.Format("2006-01-02"), &sessionID)
	})
}

func (s *Service) Readings(ctx context.Context, f model.ReadingFilter, p pagination.Params) ([]model.Reading, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Reading, error) { return s.repo.ListReadings(tx, f, p) })
}
