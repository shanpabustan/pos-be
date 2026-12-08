package model

import (
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
)

// ----- entities -----

type Tenant struct {
	ID              uuid.UUID `json:"id" gorm:"column:id"`
	Slug            string    `json:"slug" gorm:"column:slug"`
	Name            string    `json:"name" gorm:"column:name"`
	Status          string    `json:"status" gorm:"column:status"`
	CountryCode     string    `json:"country_code" gorm:"column:country_code"`
	BaseCurrency    string    `json:"base_currency" gorm:"column:base_currency"`
	DefaultTimezone string    `json:"default_timezone" gorm:"column:default_timezone"`
	DefaultLocale   string    `json:"default_locale" gorm:"column:default_locale"`
	CreatedAt       time.Time `json:"created_at" gorm:"column:created_at"`
}

type Feature struct {
	ModuleCode string      `json:"module_code" gorm:"column:module_code"`
	Name       string      `json:"name" gorm:"column:name"`
	IsCore     bool        `json:"is_core" gorm:"column:is_core"`
	IsEnabled  bool        `json:"is_enabled" gorm:"column:is_enabled"`
	Config     pgtype.JSON `json:"config" gorm:"column:config"`
}

type Setting struct {
	Key       string      `json:"key" gorm:"column:key"`
	Value     pgtype.JSON `json:"value" gorm:"column:value"`
	UpdatedAt time.Time   `json:"updated_at" gorm:"column:updated_at"`
	Version   int         `json:"version" gorm:"column:version"`
}

// ----- DTOs -----

type PutSettingRequest struct {
	Value pgtype.JSON `json:"value" validate:"required"`
}
