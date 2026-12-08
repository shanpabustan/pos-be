// Package model: webhooks, external references and import jobs.
package model

import (
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
)

type Webhook struct {
	ID            uuid.UUID        `json:"id" gorm:"column:id"`
	Name          string           `json:"name" gorm:"column:name"`
	URL           string           `json:"url" gorm:"column:url"`
	EventTypes    pgtype.TextArray `json:"event_types" gorm:"column:event_types"`
	OrgUnitScope  *uuid.UUID       `json:"org_unit_scope" gorm:"column:org_unit_scope"`
	Status        string           `json:"status" gorm:"column:status"`
	FailureCount  int              `json:"failure_count" gorm:"column:failure_count"`
	LastSuccessAt *time.Time       `json:"last_success_at" gorm:"column:last_success_at"`
	CreatedAt     time.Time        `json:"created_at" gorm:"column:created_at"`
	Version       int              `json:"version" gorm:"column:version"`
	// Secret is returned once, when the webhook is created or rotated.
	Secret string `json:"secret,omitempty" gorm:"-"`
}

type Delivery struct {
	ID           uuid.UUID  `json:"id" gorm:"column:id"`
	CreatedAt    time.Time  `json:"created_at" gorm:"column:created_at"`
	EventID      uuid.UUID  `json:"event_id" gorm:"column:event_id"`
	EventType    string     `json:"event_type" gorm:"column:event_type"`
	Status       string     `json:"status" gorm:"column:status"`
	Attempts     int        `json:"attempts" gorm:"column:attempts"`
	NextRetryAt  time.Time  `json:"next_retry_at" gorm:"column:next_retry_at"`
	ResponseCode *int       `json:"response_code" gorm:"column:response_code"`
	LastError    *string    `json:"last_error" gorm:"column:last_error"`
	DeliveredAt  *time.Time `json:"delivered_at" gorm:"column:delivered_at"`
}

type ExternalRef struct {
	ID         uuid.UUID   `json:"id" gorm:"column:id"`
	System     string      `json:"system" gorm:"column:system"`
	EntityType string      `json:"entity_type" gorm:"column:entity_type"`
	EntityID   uuid.UUID   `json:"entity_id" gorm:"column:entity_id"`
	ExternalID string      `json:"external_id" gorm:"column:external_id"`
	Metadata   pgtype.JSON `json:"metadata" gorm:"column:metadata"`
	UpdatedAt  time.Time   `json:"updated_at" gorm:"column:updated_at"`
}

type ImportJob struct {
	ID            uuid.UUID     `json:"id" gorm:"column:id"`
	JobType       string        `json:"job_type" gorm:"column:job_type"`
	Status        string        `json:"status" gorm:"column:status"`
	FileName      *string       `json:"file_name" gorm:"column:file_name"`
	TotalRows     int           `json:"total_rows" gorm:"column:total_rows"`
	SucceededRows int           `json:"succeeded_rows" gorm:"column:succeeded_rows"`
	FailedRows    int           `json:"failed_rows" gorm:"column:failed_rows"`
	StartedAt     *time.Time    `json:"started_at" gorm:"column:started_at"`
	FinishedAt    *time.Time    `json:"finished_at" gorm:"column:finished_at"`
	CreatedAt     time.Time     `json:"created_at" gorm:"column:created_at"`
	Errors        []ImportError `json:"errors,omitempty" gorm:"-"`
}

type ImportError struct {
	RowNo   int         `json:"row_no" gorm:"column:row_no"`
	Error   string      `json:"error" gorm:"column:error"`
	RowData pgtype.JSON `json:"row_data" gorm:"column:row_data"`
}

// ------------------------------------------------------------------- DTOs --

type CreateWebhookRequest struct {
	Name         string     `json:"name" validate:"required,max=100"`
	URL          string     `json:"url" validate:"required,url,max=500"`
	EventTypes   []string   `json:"event_types" validate:"required,min=1,max=50,dive,required,max=60"`
	OrgUnitScope *uuid.UUID `json:"org_unit_scope"`
}

type UpdateWebhookRequest struct {
	Version    int      `json:"version" validate:"required,min=1"`
	Name       *string  `json:"name" validate:"omitempty,max=100"`
	URL        *string  `json:"url" validate:"omitempty,url,max=500"`
	EventTypes []string `json:"event_types" validate:"omitempty,max=50,dive,required,max=60"`
	Status     *string  `json:"status" validate:"omitempty,oneof=active paused disabled"`
}

type DeliveryFilter struct {
	Status string `query:"status" validate:"omitempty,oneof=pending succeeded failed dead"`
}

type ExternalRefFilter struct {
	System     string     `query:"system" validate:"required,max=50"`
	EntityType string     `query:"entity_type" validate:"required,max=50"`
	ExternalID string     `query:"external_id" validate:"omitempty,max=200"`
	EntityID   *uuid.UUID `query:"entity_id"`
}

type PutExternalRefRequest struct {
	System     string      `json:"system" validate:"required,max=50"`
	EntityType string      `json:"entity_type" validate:"required,max=50"`
	EntityID   uuid.UUID   `json:"entity_id" validate:"required"`
	ExternalID string      `json:"external_id" validate:"required,max=200"`
	Metadata   pgtype.JSON `json:"metadata"`
}
