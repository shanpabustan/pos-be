// Package model: audit log rows and business events.
package model

import (
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type LogEntry struct {
	ID               uuid.UUID   `json:"id" gorm:"column:id"`
	OccurredAt       time.Time   `json:"occurred_at" gorm:"column:occurred_at"`
	ActorUserID      *uuid.UUID  `json:"actor_user_id" gorm:"column:actor_user_id"`
	ActorAPIClientID *uuid.UUID  `json:"actor_api_client_id" gorm:"column:actor_api_client_id"`
	IP               *string     `json:"ip" gorm:"column:ip"`
	TerminalID       *uuid.UUID  `json:"terminal_id" gorm:"column:terminal_id"`
	RequestID        *string     `json:"request_id" gorm:"column:request_id"`
	Action           string      `json:"action" gorm:"column:action"`
	EntityType       string      `json:"entity_type" gorm:"column:entity_type"`
	EntityID         *uuid.UUID  `json:"entity_id" gorm:"column:entity_id"`
	Before           pgtype.JSON `json:"before" gorm:"column:before"`
	After            pgtype.JSON `json:"after" gorm:"column:after"`
}

type BusinessEvent struct {
	OccurredAt  time.Time        `json:"occurred_at" gorm:"column:occurred_at"`
	Event       string           `json:"event" gorm:"column:event"`
	ActorUserID *uuid.UUID       `json:"actor_user_id" gorm:"column:actor_user_id"`
	LocationID  uuid.UUID        `json:"location_id" gorm:"column:location_id"`
	TerminalID  *uuid.UUID       `json:"terminal_id" gorm:"column:terminal_id"`
	DocType     string           `json:"doc_type" gorm:"column:doc_type"`
	DocID       uuid.UUID        `json:"doc_id" gorm:"column:doc_id"`
	DocNo       *string          `json:"doc_no" gorm:"column:doc_no"`
	Amount      *decimal.Decimal `json:"amount" gorm:"column:amount"`
	Reason      *string          `json:"reason" gorm:"column:reason"`
}

type LogFilter struct {
	EntityType  string     `query:"entity_type" validate:"omitempty,max=80"`
	EntityID    *uuid.UUID `query:"entity_id"`
	ActorUserID *uuid.UUID `query:"actor_user_id"`
	RequestID   string     `query:"request_id" validate:"omitempty,max=100"`
	From        string     `query:"from" validate:"omitempty,datetime=2006-01-02"`
	To          string     `query:"to" validate:"omitempty,datetime=2006-01-02"`
}

type EventFilter struct {
	Event      string     `query:"event" validate:"omitempty,max=40"`
	LocationID *uuid.UUID `query:"location_id"`
	From       string     `query:"from" validate:"omitempty,datetime=2006-01-02"`
	To         string     `query:"to" validate:"omitempty,datetime=2006-01-02"`
}
