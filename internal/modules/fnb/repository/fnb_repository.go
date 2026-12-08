package repository

import (
	"encoding/json"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/fnb/model"
	"golang-template-v3.2/internal/modules/fnb/script"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/pgtype"
	"golang-template-v3.2/internal/shared/sqlx"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (Repository) ListAreas(tx *gorm.DB, loc uuid.UUID) ([]model.Area, error) {
	var out []model.Area
	return out, database.ScanAll(tx.Raw(script.ListAreas, loc), &out)
}

func (Repository) InsertArea(tx *gorm.DB, in model.CreateAreaRequest) (*model.Area, error) {
	var a model.Area
	return &a, database.ScanOne(tx.Raw(script.InsertArea, in.LocationID, in.Code, in.Name, in.SortOrder), &a, "area")
}

func (Repository) ListTables(tx *gorm.DB, f model.LocationFilter) ([]model.Table, error) {
	st := sqlx.Str(f.Status)
	var out []model.Table
	return out, database.ScanAll(tx.Raw(script.ListTables, f.LocationID, st, st), &out)
}

func (Repository) GetTable(tx *gorm.DB, id uuid.UUID) (*model.Table, error) {
	var t model.Table
	return &t, database.ScanOne(tx.Raw(script.GetTable, id), &t, "table")
}

func (Repository) InsertTable(tx *gorm.DB, in model.CreateTableRequest) (uuid.UUID, error) {
	return database.ScanID(tx.Raw(script.InsertTable, in.LocationID, in.AreaID, in.Code, in.Capacity, in.PosX, in.PosY), "table")
}

func (Repository) SetTableStatus(tx *gorm.DB, id uuid.UUID, status string) error {
	_, err := database.ScanID(tx.Raw(script.SetTableStatus, status, id), "table without an open tab")
	return err
}

func (Repository) ListStations(tx *gorm.DB, loc uuid.UUID) ([]model.Station, error) {
	var out []model.Station
	return out, database.ScanAll(tx.Raw(script.ListStations, loc), &out)
}

func (Repository) InsertStation(tx *gorm.DB, in model.CreateStationRequest) (*model.Station, error) {
	ids := make(pgtype.TextArray, len(in.CategoryIDs))
	for i, c := range in.CategoryIDs {
		ids[i] = c.String()
	}
	var s model.Station
	return &s, database.ScanOne(tx.Raw(script.InsertStation, in.LocationID, in.Code, in.Name, ids, in.IsDefault), &s, "station")
}

// ------------------------------------------------------------------ orders --

func (Repository) ListOrders(tx *gorm.DB, f model.LocationFilter, p pagination.Params) ([]model.Order, error) {
	var out []model.Order
	return out, database.ScanAll(tx.Raw(script.ListOrders, f.LocationID, sqlx.Str(f.Status), p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetOrder(tx *gorm.DB, id uuid.UUID) (*model.Order, error) {
	var o model.Order
	if err := database.ScanOne(tx.Raw(script.GetOrder, id), &o, "order"); err != nil {
		return nil, err
	}
	return &o, database.ScanAll(tx.Raw(script.OrderItems, id), &o.Items)
}

func (Repository) ItemOrder(tx *gorm.DB, itemID uuid.UUID) (uuid.UUID, error) {
	return database.ScanID(tx.Raw(script.ItemOrder, itemID), "order item")
}

func (Repository) OpenOrder(tx *gorm.DB, in model.OpenOrderRequest) (uuid.UUID, error) {
	b, err := json.Marshal(in)
	if err != nil {
		return uuid.Nil, err
	}
	return database.ScanID(tx.Raw(script.OpenOrder, string(b)), "order")
}

func (Repository) AddItems(tx *gorm.DB, orderID uuid.UUID, items []model.ItemInput) error {
	b, err := json.Marshal(items)
	if err != nil {
		return err
	}
	return tx.Exec(script.AddItems, orderID, string(b)).Error
}

func (Repository) Fire(tx *gorm.DB, orderID uuid.UUID, course *int) error {
	return tx.Exec(script.Fire, orderID, course).Error
}

func (Repository) VoidItem(tx *gorm.DB, itemID uuid.UUID, reason string) error {
	_, err := database.ScanID(tx.Raw(script.VoidItem, itemID, reason), "order item")
	return err
}

func (Repository) CancelOrder(tx *gorm.DB, id uuid.UUID, reason string) error {
	_, err := database.ScanID(tx.Raw(script.CancelOrder, id, reason), "order")
	return err
}

func (Repository) CloseOrder(tx *gorm.DB, id uuid.UUID, in model.CloseOrderRequest) (json.RawMessage, error) {
	b, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	var r struct {
		Result string `gorm:"column:result"`
	}
	if err := database.ScanOne(tx.Raw(script.CloseOrder, id, string(b)), &r, "order"); err != nil {
		return nil, err
	}
	return json.RawMessage(r.Result), nil
}

// ----------------------------------------------------------------- kitchen --

func (Repository) ListTickets(tx *gorm.DB, f model.TicketFilter) ([]model.Ticket, error) {
	st := sqlx.Str(f.Status)
	var out []model.Ticket
	return out, database.ScanAll(tx.Raw(script.ListTickets, f.StationID, st, st), &out)
}

func (Repository) SetTicketStatus(tx *gorm.DB, id uuid.UUID, status string) error {
	_, err := database.ScanID(tx.Raw(script.TicketStatus, id, status), "ticket")
	return err
}

// ------------------------------------------------------------ reservations --

func (Repository) ListReservations(tx *gorm.DB, f model.ReservationFilter) ([]model.Reservation, error) {
	d := sqlx.Str(f.Date)
	var out []model.Reservation
	return out, database.ScanAll(tx.Raw(script.ListReservations, f.LocationID, d, f.LocationID, d, f.LocationID), &out)
}

func (Repository) InsertReservation(tx *gorm.DB, in model.CreateReservationRequest) (*model.Reservation, error) {
	var r model.Reservation
	return &r, database.ScanOne(tx.Raw(script.InsertReservation, in.LocationID, in.TableID, in.CustomerID, in.GuestName,
		in.Phone, in.PartySize, in.ReservedFor, in.DurationMinutes, in.Notes), &r, "reservation")
}

func (Repository) SetReservationStatus(tx *gorm.DB, id uuid.UUID, in model.ReservationStatusRequest) (*model.Reservation, error) {
	var r model.Reservation
	return &r, database.UpdateVersioned(tx, &r, "reservation", script.SetReservationStatus,
		[]any{in.Status, id, in.Version}, script.ReservationExists, id)
}

func (Repository) Seat(tx *gorm.DB, id uuid.UUID, terminal, server *uuid.UUID) (uuid.UUID, error) {
	return database.ScanID(tx.Raw(script.Seat, id, terminal, server), "reservation")
}
