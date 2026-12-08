// Package model: F&B floor, tabs, kitchen tickets and reservations.
package model

import (
	"encoding/json"
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Area struct {
	ID         uuid.UUID `json:"id" gorm:"column:id"`
	LocationID uuid.UUID `json:"location_id" gorm:"column:location_id"`
	Code       string    `json:"code" gorm:"column:code"`
	Name       string    `json:"name" gorm:"column:name"`
	SortOrder  int       `json:"sort_order" gorm:"column:sort_order"`
}

type Table struct {
	ID         uuid.UUID  `json:"id" gorm:"column:id"`
	LocationID uuid.UUID  `json:"location_id" gorm:"column:location_id"`
	AreaID     *uuid.UUID `json:"area_id" gorm:"column:area_id"`
	Code       string     `json:"code" gorm:"column:code"`
	Capacity   int        `json:"capacity" gorm:"column:capacity"`
	Status     string     `json:"status" gorm:"column:status"`
	PosX       *int       `json:"pos_x" gorm:"column:pos_x"`
	PosY       *int       `json:"pos_y" gorm:"column:pos_y"`
	OpenOrder  *uuid.UUID `json:"open_order_id" gorm:"column:open_order_id"`
	Version    int        `json:"version" gorm:"column:version"`
}

type Station struct {
	ID          uuid.UUID        `json:"id" gorm:"column:id"`
	LocationID  uuid.UUID        `json:"location_id" gorm:"column:location_id"`
	Code        string           `json:"code" gorm:"column:code"`
	Name        string           `json:"name" gorm:"column:name"`
	CategoryIDs pgtype.TextArray `json:"category_ids" gorm:"column:category_ids"`
	IsDefault   bool             `json:"is_default" gorm:"column:is_default"`
}

type Order struct {
	ID                 uuid.UUID   `json:"id" gorm:"column:id"`
	LocationID         uuid.UUID   `json:"location_id" gorm:"column:location_id"`
	TerminalID         *uuid.UUID  `json:"terminal_id" gorm:"column:terminal_id"`
	TableID            *uuid.UUID  `json:"table_id" gorm:"column:table_id"`
	OrderType          string      `json:"order_type" gorm:"column:order_type"`
	Covers             int         `json:"covers" gorm:"column:covers"`
	ServerMembershipID *uuid.UUID  `json:"server_membership_id" gorm:"column:server_membership_id"`
	CustomerID         *uuid.UUID  `json:"customer_id" gorm:"column:customer_id"`
	Status             string      `json:"status" gorm:"column:status"`
	OpenedAt           time.Time   `json:"opened_at" gorm:"column:opened_at"`
	ClosedAt           *time.Time  `json:"closed_at" gorm:"column:closed_at"`
	SaleID             *uuid.UUID  `json:"sale_id" gorm:"column:sale_id"`
	Notes              *string     `json:"notes" gorm:"column:notes"`
	Items              []OrderItem `json:"items,omitempty" gorm:"-"`
}

type OrderItem struct {
	ID         uuid.UUID       `json:"id" gorm:"column:id"`
	LineNo     int             `json:"line_no" gorm:"column:line_no"`
	VariantID  uuid.UUID       `json:"variant_id" gorm:"column:variant_id"`
	SKU        string          `json:"sku" gorm:"column:sku"`
	Name       string          `json:"name" gorm:"column:name"`
	Qty        decimal.Decimal `json:"qty" gorm:"column:qty"`
	Modifiers  pgtype.JSON     `json:"modifiers" gorm:"column:modifiers"`
	Notes      *string         `json:"notes" gorm:"column:notes"`
	Course     int             `json:"course" gorm:"column:course"`
	StationID  *uuid.UUID      `json:"station_id" gorm:"column:station_id"`
	FireStatus string          `json:"fire_status" gorm:"column:fire_status"`
	FiredAt    *time.Time      `json:"fired_at" gorm:"column:fired_at"`
	VoidReason *string         `json:"void_reason" gorm:"column:void_reason"`
}

type Ticket struct {
	ID        uuid.UUID   `json:"id" gorm:"column:id"`
	OrderID   uuid.UUID   `json:"order_id" gorm:"column:order_id"`
	StationID uuid.UUID   `json:"station_id" gorm:"column:station_id"`
	TicketNo  int         `json:"ticket_no" gorm:"column:ticket_no"`
	Course    *int        `json:"course" gorm:"column:course"`
	Status    string      `json:"status" gorm:"column:status"`
	TableCode *string     `json:"table_code" gorm:"column:table_code"`
	CreatedAt time.Time   `json:"created_at" gorm:"column:created_at"`
	ReadyAt   *time.Time  `json:"ready_at" gorm:"column:ready_at"`
	Items     pgtype.JSON `json:"items" gorm:"column:items"` // [{name, qty, modifiers, notes, status}]
}

type Reservation struct {
	ID              uuid.UUID  `json:"id" gorm:"column:id"`
	LocationID      uuid.UUID  `json:"location_id" gorm:"column:location_id"`
	TableID         *uuid.UUID `json:"table_id" gorm:"column:table_id"`
	CustomerID      *uuid.UUID `json:"customer_id" gorm:"column:customer_id"`
	GuestName       string     `json:"guest_name" gorm:"column:guest_name"`
	Phone           *string    `json:"phone" gorm:"column:phone"`
	PartySize       int        `json:"party_size" gorm:"column:party_size"`
	ReservedFor     time.Time  `json:"reserved_for" gorm:"column:reserved_for"`
	DurationMinutes int        `json:"duration_minutes" gorm:"column:duration_minutes"`
	EndsAt          time.Time  `json:"ends_at" gorm:"column:ends_at"`
	Status          string     `json:"status" gorm:"column:status"`
	OrderID         *uuid.UUID `json:"order_id" gorm:"column:order_id"`
	Notes           *string    `json:"notes" gorm:"column:notes"`
	Version         int        `json:"version" gorm:"column:version"`
}

// ------------------------------------------------------------------- DTOs --

type LocationFilter struct {
	LocationID uuid.UUID `query:"location_id" validate:"required"`
	Status     string    `query:"status" validate:"omitempty,max=20"`
}

type CreateAreaRequest struct {
	LocationID uuid.UUID `json:"location_id" validate:"required"`
	Code       string    `json:"code" validate:"required,max=20"`
	Name       string    `json:"name" validate:"required,max=100"`
	SortOrder  int       `json:"sort_order"`
}

type CreateTableRequest struct {
	LocationID uuid.UUID  `json:"location_id" validate:"required"`
	AreaID     *uuid.UUID `json:"area_id"`
	Code       string     `json:"code" validate:"required,max=20"`
	Capacity   int        `json:"capacity" validate:"omitempty,min=1,max=100"`
	PosX       *int       `json:"pos_x"`
	PosY       *int       `json:"pos_y"`
}

type TableStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=available reserved cleaning out_of_service"`
}

type CreateStationRequest struct {
	LocationID  uuid.UUID   `json:"location_id" validate:"required"`
	Code        string      `json:"code" validate:"required,max=20"`
	Name        string      `json:"name" validate:"required,max=100"`
	CategoryIDs []uuid.UUID `json:"category_ids" validate:"max=100"`
	IsDefault   bool        `json:"is_default"`
}

type OpenOrderRequest struct {
	LocationID         *uuid.UUID `json:"location_id,omitempty" validate:"required_without=TableID"`
	TableID            *uuid.UUID `json:"table_id,omitempty"`
	OrderType          string     `json:"order_type,omitempty" validate:"omitempty,oneof=dine_in takeout delivery"`
	Covers             int        `json:"covers,omitempty" validate:"omitempty,min=1,max=100"`
	TerminalID         *uuid.UUID `json:"terminal_id,omitempty"`
	CustomerID         *uuid.UUID `json:"customer_id,omitempty"`
	Notes              *string    `json:"notes,omitempty" validate:"omitempty,max=500"`
	ServerMembershipID *uuid.UUID `json:"server_membership_id,omitempty"` // set by the server
}

type ModifierInput struct {
	ModifierOptionID uuid.UUID        `json:"modifier_option_id" validate:"required"`
	Qty              *decimal.Decimal `json:"qty,omitempty"`
}

type ItemInput struct {
	VariantID uuid.UUID       `json:"variant_id" validate:"required"`
	Qty       decimal.Decimal `json:"qty" validate:"dgt0"`
	Modifiers []ModifierInput `json:"modifiers,omitempty" validate:"omitempty,max=30,dive"`
	Notes     *string         `json:"notes,omitempty" validate:"omitempty,max=300"`
	Course    int             `json:"course,omitempty" validate:"omitempty,min=1,max=9"`
}

type AddItemsRequest struct {
	Items []ItemInput `json:"items" validate:"required,min=1,max=100,dive"`
}

type FireRequest struct {
	Course *int `json:"course" validate:"omitempty,min=1,max=9"`
}

type ReasonRequest struct {
	Reason string `json:"reason" validate:"required,max=300"`
}

// CloseOrderRequest pays the tab. payments use the POS sale shape.
type CloseOrderRequest struct {
	ClientTxnID   uuid.UUID                  `json:"client_txn_id" validate:"required"`
	TerminalID    *uuid.UUID                 `json:"terminal_id,omitempty"`
	CustomerID    *uuid.UUID                 `json:"customer_id,omitempty"`
	Payments      json.RawMessage            `json:"payments" validate:"required"`
	LineDiscounts map[string]json.RawMessage `json:"line_discounts,omitempty"` // order item id -> discounts
	Cashier       *uuid.UUID                 `json:"cashier_membership_id,omitempty"`
}

type TicketFilter struct {
	StationID uuid.UUID `query:"station_id" validate:"required"`
	Status    string    `query:"status" validate:"omitempty,oneof=new in_progress ready bumped"`
}

type TicketStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=in_progress ready bumped"`
}

type ReservationFilter struct {
	LocationID uuid.UUID `query:"location_id" validate:"required"`
	Date       string    `query:"date" validate:"omitempty,datetime=2006-01-02"`
}

type CreateReservationRequest struct {
	LocationID      uuid.UUID  `json:"location_id" validate:"required"`
	TableID         *uuid.UUID `json:"table_id"`
	CustomerID      *uuid.UUID `json:"customer_id"`
	GuestName       string     `json:"guest_name" validate:"required,max=100"`
	Phone           *string    `json:"phone" validate:"omitempty,max=30"`
	PartySize       int        `json:"party_size" validate:"required,min=1,max=100"`
	ReservedFor     time.Time  `json:"reserved_for" validate:"required"`
	DurationMinutes *int       `json:"duration_minutes" validate:"omitempty,min=15,max=600"`
	Notes           *string    `json:"notes" validate:"omitempty,max=500"`
}

type ReservationStatusRequest struct {
	Version int    `json:"version" validate:"required,min=1"`
	Status  string `json:"status" validate:"required,oneof=cancelled no_show"`
}

type SeatRequest struct {
	TerminalID *uuid.UUID `json:"terminal_id"`
}
