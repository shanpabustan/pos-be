// Package model: CRM entities and DTOs (customers, groups; loyalty in Phase 4).
package model

import (
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
)

type CustomerGroup struct {
	ID          uuid.UUID `json:"id" gorm:"column:id"`
	Code        string    `json:"code" gorm:"column:code"`
	Name        string    `json:"name" gorm:"column:name"`
	Description *string   `json:"description" gorm:"column:description"`
	Status      string    `json:"status" gorm:"column:status"`
	Version     int       `json:"version" gorm:"column:version"`
}

type Customer struct {
	ID              uuid.UUID        `json:"id" gorm:"column:id"`
	CustomerNo      string           `json:"customer_no" gorm:"column:customer_no"`
	Name            string           `json:"name" gorm:"column:name"`
	Phone           *string          `json:"phone" gorm:"column:phone"`
	Email           *string          `json:"email" gorm:"column:email"`
	BirthDate       *time.Time       `json:"birth_date" gorm:"column:birth_date"`
	TaxID           *string          `json:"tax_id" gorm:"column:tax_id"`
	Addresses       pgtype.JSON      `json:"addresses" gorm:"column:addresses"`
	Consent         pgtype.JSON      `json:"consent" gorm:"column:consent"`
	HomeLocationID  *uuid.UUID       `json:"home_location_id" gorm:"column:home_location_id"`
	CustomerGroupID *uuid.UUID       `json:"customer_group_id" gorm:"column:customer_group_id"`
	Status          string           `json:"status" gorm:"column:status"`
	Notes           *string          `json:"notes" gorm:"column:notes"`
	Tags            pgtype.TextArray `json:"tags" gorm:"column:tags"`
	CreatedAt       time.Time        `json:"created_at" gorm:"column:created_at"`
	Version         int              `json:"version" gorm:"column:version"`
}

// ----- DTOs -----

type CreateGroupRequest struct {
	Code        string  `json:"code" validate:"required,max=30"`
	Name        string  `json:"name" validate:"required,max=100"`
	Description *string `json:"description" validate:"omitempty,max=500"`
}

type CustomerFilter struct {
	Q       string     `query:"q" validate:"omitempty,max=100"` // name, phone, email or customer_no
	GroupID *uuid.UUID `query:"customer_group_id"`
	Status  string     `query:"status" validate:"omitempty,oneof=active inactive blocked anonymized"`
}

type CreateCustomerRequest struct {
	CustomerNo      *string     `json:"customer_no" validate:"omitempty,max=30"` // default: numbering sequence
	Name            string      `json:"name" validate:"required,max=200"`
	Phone           *string     `json:"phone" validate:"omitempty,max=30"`
	Email           *string     `json:"email" validate:"omitempty,email,max=254"`
	BirthDate       *string     `json:"birth_date" validate:"omitempty,datetime=2006-01-02"`
	TaxID           *string     `json:"tax_id" validate:"omitempty,max=50"`
	Addresses       pgtype.JSON `json:"addresses"`
	Consent         pgtype.JSON `json:"consent"`
	HomeLocationID  *uuid.UUID  `json:"home_location_id"`
	CustomerGroupID *uuid.UUID  `json:"customer_group_id"`
	Notes           *string     `json:"notes" validate:"omitempty,max=2000"`
	Tags            []string    `json:"tags" validate:"omitempty,dive,max=50"`
}

type UpdateCustomerRequest struct {
	Version         int         `json:"version" validate:"required,min=1"`
	Name            *string     `json:"name" validate:"omitempty,max=200"`
	Phone           *string     `json:"phone" validate:"omitempty,max=30"`
	Email           *string     `json:"email" validate:"omitempty,email,max=254"`
	BirthDate       *string     `json:"birth_date" validate:"omitempty,datetime=2006-01-02"`
	TaxID           *string     `json:"tax_id" validate:"omitempty,max=50"`
	Addresses       pgtype.JSON `json:"addresses"`
	Consent         pgtype.JSON `json:"consent"`
	HomeLocationID  *uuid.UUID  `json:"home_location_id"`
	CustomerGroupID *uuid.UUID  `json:"customer_group_id"`
	Status          *string     `json:"status" validate:"omitempty,oneof=active inactive blocked"`
	Notes           *string     `json:"notes" validate:"omitempty,max=2000"`
	Tags            []string    `json:"tags" validate:"omitempty,dive,max=50"`
}
