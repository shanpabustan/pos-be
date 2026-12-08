// Package service: F&B use cases. Tab rules (one open tab per table,
// reservations, routing, stock holds, billing via sales.post_sale) live in the
// fnb.* DB functions; this layer adds scope checks and the acting server.
package service

import (
	"context"
	"encoding/json"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/fnb/model"
	"golang-template-v3.2/internal/modules/fnb/repository"
	"golang-template-v3.2/internal/shared/authz"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/reqctx"
	"golang-template-v3.2/internal/shared/sqlx"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Service struct {
	db   *database.DB
	repo *repository.Repository
}

func New(db *database.DB, repo *repository.Repository) *Service { return &Service{db: db, repo: repo} }

func me(ctx context.Context) *uuid.UUID {
	if rc := reqctx.From(ctx); rc != nil && rc.Principal == reqctx.PrincipalUser {
		return &rc.MembershipID
	}
	return nil
}

// ------------------------------------------------------------------- floor --

func (s *Service) Areas(ctx context.Context, f model.LocationFilter) ([]model.Area, error) {
	out, err := database.Read(ctx, s.db, func(tx *gorm.DB) ([]model.Area, error) { return s.repo.ListAreas(tx, f.LocationID) })
	return sqlx.OrEmpty(out), err
}

func (s *Service) CreateArea(ctx context.Context, in model.CreateAreaRequest) (*model.Area, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Area, error) { return s.repo.InsertArea(tx, in) })
}

func (s *Service) Tables(ctx context.Context, f model.LocationFilter) ([]model.Table, error) {
	out, err := database.Read(ctx, s.db, func(tx *gorm.DB) ([]model.Table, error) { return s.repo.ListTables(tx, f) })
	return sqlx.OrEmpty(out), err
}

func (s *Service) CreateTable(ctx context.Context, in model.CreateTableRequest) (*model.Table, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Table, error) {
		id, err := s.repo.InsertTable(tx, in)
		if err != nil {
			return nil, err
		}
		return s.repo.GetTable(tx, id)
	})
}

func (s *Service) SetTableStatus(ctx context.Context, id uuid.UUID, in model.TableStatusRequest) (*model.Table, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Table, error) {
		if err := s.repo.SetTableStatus(tx, id, in.Status); err != nil {
			return nil, err
		}
		return s.repo.GetTable(tx, id)
	})
}

func (s *Service) Stations(ctx context.Context, f model.LocationFilter) ([]model.Station, error) {
	out, err := database.Read(ctx, s.db, func(tx *gorm.DB) ([]model.Station, error) { return s.repo.ListStations(tx, f.LocationID) })
	return sqlx.OrEmpty(out), err
}

func (s *Service) CreateStation(ctx context.Context, in model.CreateStationRequest) (*model.Station, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Station, error) { return s.repo.InsertStation(tx, in) })
}

// -------------------------------------------------------------------- tabs --

func (s *Service) Orders(ctx context.Context, f model.LocationFilter, p pagination.Params) ([]model.Order, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Order, error) { return s.repo.ListOrders(tx, f, p) })
}

func (s *Service) Order(ctx context.Context, id uuid.UUID) (*model.Order, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.Order, error) { return s.repo.GetOrder(tx, id) })
}

func (s *Service) OpenOrder(ctx context.Context, in model.OpenOrderRequest) (*model.Order, error) {
	in.ServerMembershipID = me(ctx)
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Order, error) {
		id, err := s.repo.OpenOrder(tx, in)
		if err != nil {
			return nil, err
		}
		o, err := s.repo.GetOrder(tx, id)
		if err != nil {
			return nil, err
		}
		return o, authz.RequireLocation(ctx, o.LocationID)
	})
}

// onOrder loads the order (RLS + scope), runs fn, returns the refreshed order.
func (s *Service) onOrder(ctx context.Context, id uuid.UUID, fn func(tx *gorm.DB) error) (*model.Order, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Order, error) {
		o, err := s.repo.GetOrder(tx, id)
		if err != nil {
			return nil, err
		}
		if err := authz.RequireLocation(ctx, o.LocationID); err != nil {
			return nil, err
		}
		if err := fn(tx); err != nil {
			return nil, err
		}
		return s.repo.GetOrder(tx, id)
	})
}

func (s *Service) AddItems(ctx context.Context, id uuid.UUID, in model.AddItemsRequest) (*model.Order, error) {
	return s.onOrder(ctx, id, func(tx *gorm.DB) error { return s.repo.AddItems(tx, id, in.Items) })
}

func (s *Service) Fire(ctx context.Context, id uuid.UUID, in model.FireRequest) (*model.Order, error) {
	return s.onOrder(ctx, id, func(tx *gorm.DB) error { return s.repo.Fire(tx, id, in.Course) })
}

func (s *Service) Cancel(ctx context.Context, id uuid.UUID, in model.ReasonRequest) (*model.Order, error) {
	return s.onOrder(ctx, id, func(tx *gorm.DB) error { return s.repo.CancelOrder(tx, id, in.Reason) })
}

func (s *Service) VoidItem(ctx context.Context, itemID uuid.UUID, in model.ReasonRequest) (*model.Order, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Order, error) {
		orderID, err := s.repo.ItemOrder(tx, itemID)
		if err != nil {
			return nil, err
		}
		o, err := s.repo.GetOrder(tx, orderID)
		if err != nil {
			return nil, err
		}
		if err := authz.RequireLocation(ctx, o.LocationID); err != nil {
			return nil, err
		}
		if err := s.repo.VoidItem(tx, itemID, in.Reason); err != nil {
			return nil, err
		}
		return s.repo.GetOrder(tx, orderID)
	})
}

// Close pays the tab; the result is the sales.post_sale result plus order_id.
func (s *Service) Close(ctx context.Context, id uuid.UUID, in model.CloseOrderRequest) (json.RawMessage, error) {
	in.Cashier = me(ctx)
	return database.Write(ctx, s.db, func(tx *gorm.DB) (json.RawMessage, error) {
		o, err := s.repo.GetOrder(tx, id)
		if err != nil {
			return nil, err
		}
		if err := authz.RequireLocation(ctx, o.LocationID); err != nil {
			return nil, err
		}
		return s.repo.CloseOrder(tx, id, in)
	})
}

// ----------------------------------------------------------------- kitchen --

func (s *Service) Tickets(ctx context.Context, f model.TicketFilter) ([]model.Ticket, error) {
	out, err := database.Read(ctx, s.db, func(tx *gorm.DB) ([]model.Ticket, error) { return s.repo.ListTickets(tx, f) })
	return sqlx.OrEmpty(out), err
}

func (s *Service) SetTicketStatus(ctx context.Context, id uuid.UUID, in model.TicketStatusRequest) (map[string]string, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (map[string]string, error) {
		return map[string]string{"status": in.Status}, s.repo.SetTicketStatus(tx, id, in.Status)
	})
}

// ------------------------------------------------------------ reservations --

func (s *Service) Reservations(ctx context.Context, f model.ReservationFilter) ([]model.Reservation, error) {
	out, err := database.Read(ctx, s.db, func(tx *gorm.DB) ([]model.Reservation, error) { return s.repo.ListReservations(tx, f) })
	return sqlx.OrEmpty(out), err
}

func (s *Service) CreateReservation(ctx context.Context, in model.CreateReservationRequest) (*model.Reservation, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Reservation, error) { return s.repo.InsertReservation(tx, in) })
}

func (s *Service) SetReservationStatus(ctx context.Context, id uuid.UUID, in model.ReservationStatusRequest) (*model.Reservation, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Reservation, error) { return s.repo.SetReservationStatus(tx, id, in) })
}

func (s *Service) Seat(ctx context.Context, id uuid.UUID, in model.SeatRequest) (*model.Order, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Order, error) {
		orderID, err := s.repo.Seat(tx, id, in.TerminalID, me(ctx))
		if err != nil {
			return nil, err
		}
		return s.repo.GetOrder(tx, orderID)
	})
}
