package model

import (
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
)

// ----- entities -----

type Permission struct {
	Code        string `json:"code" gorm:"column:code"`
	ModuleCode  string `json:"module_code" gorm:"column:module_code"`
	Description string `json:"description" gorm:"column:description"`
}

type Role struct {
	ID          uuid.UUID        `json:"id" gorm:"column:id"`
	Code        string           `json:"code" gorm:"column:code"`
	Name        string           `json:"name" gorm:"column:name"`
	Description *string          `json:"description" gorm:"column:description"`
	IsSystem    bool             `json:"is_system" gorm:"column:is_system"`
	Permissions pgtype.TextArray `json:"permissions" gorm:"column:permissions"`
	Version     int              `json:"version" gorm:"column:version"`
}

type Membership struct {
	ID                uuid.UUID  `json:"id" gorm:"column:id"`
	UserID            uuid.UUID  `json:"user_id" gorm:"column:user_id"`
	DisplayName       string     `json:"display_name" gorm:"column:display_name"`
	Email             *string    `json:"email" gorm:"column:email"`
	EmployeeCode      *string    `json:"employee_code" gorm:"column:employee_code"`
	Status            string     `json:"status" gorm:"column:status"`
	DefaultLocationID *uuid.UUID `json:"default_location_id" gorm:"column:default_location_id"`
	JoinedAt          time.Time  `json:"joined_at" gorm:"column:joined_at"`
	// IsPlatformSupport marks a time-boxed platform support membership.
	IsPlatformSupport bool `json:"is_platform_support" gorm:"column:is_platform_support"`
	HasPIN            bool `json:"has_pin" gorm:"column:has_pin"`
	Version           int  `json:"version" gorm:"column:version"`
}

type RoleAssignment struct {
	ID           uuid.UUID  `json:"id" gorm:"column:id"`
	MembershipID uuid.UUID  `json:"membership_id" gorm:"column:membership_id"`
	RoleID       uuid.UUID  `json:"role_id" gorm:"column:role_id"`
	RoleCode     string     `json:"role_code" gorm:"column:role_code"`
	RoleName     string     `json:"role_name" gorm:"column:role_name"`
	OrgUnitID    uuid.UUID  `json:"org_unit_id" gorm:"column:org_unit_id"`
	OrgUnitCode  string     `json:"org_unit_code" gorm:"column:org_unit_code"`
	OrgUnitName  string     `json:"org_unit_name" gorm:"column:org_unit_name"`
	ValidFrom    time.Time  `json:"valid_from" gorm:"column:valid_from"`
	ValidTo      *time.Time `json:"valid_to" gorm:"column:valid_to"`
}

// ----- DTOs -----

type CreateRoleRequest struct {
	Code        string   `json:"code" validate:"required,max=50"`
	Name        string   `json:"name" validate:"required,max=100"`
	Description *string  `json:"description" validate:"omitempty,max=500"`
	Permissions []string `json:"permissions" validate:"dive,dotted"`
}

type UpdateRoleRequest struct {
	Version     int     `json:"version" validate:"required,min=1"`
	Name        *string `json:"name" validate:"omitempty,max=100"`
	Description *string `json:"description" validate:"omitempty,max=500"`
}

type SetRolePermissionsRequest struct {
	Permissions []string `json:"permissions" validate:"required,dive,dotted"`
}

type MembershipFilter struct {
	Status string `query:"status" validate:"omitempty,oneof=invited active suspended left"`
	Q      string `query:"q" validate:"omitempty,max=100"`
}

type UpdateMembershipRequest struct {
	Version           int        `json:"version" validate:"required,min=1"`
	EmployeeCode      *string    `json:"employee_code" validate:"omitempty,max=50"`
	Status            *string    `json:"status" validate:"omitempty,oneof=active suspended left"`
	DefaultLocationID *uuid.UUID `json:"default_location_id"`
}

type AssignRoleRequest struct {
	RoleID    uuid.UUID  `json:"role_id" validate:"required"`
	OrgUnitID uuid.UUID  `json:"org_unit_id" validate:"required"`
	ValidTo   *time.Time `json:"valid_to"`
}

// CreateMembershipRequest adds a person to the tenant. The global user is
// created when the email is new (with password, or a temporary one that is
// returned once); an existing user keeps their password.
type CreateMembershipRequest struct {
	Email             string              `json:"email" validate:"required,email,max=254"`
	DisplayName       string              `json:"display_name" validate:"omitempty,max=120"`
	Password          string              `json:"password,omitempty" validate:"omitempty,min=10,max=256"`
	EmployeeCode      *string             `json:"employee_code,omitempty" validate:"omitempty,max=50"`
	DefaultLocationID *uuid.UUID          `json:"default_location_id,omitempty"`
	Roles             []AssignRoleRequest `json:"roles" validate:"required,min=1,max=20,dive"`
}

type CreateMembershipResult struct {
	Membership
	UserCreated       bool    `json:"user_created"`
	TemporaryPassword *string `json:"temporary_password,omitempty"`
}
