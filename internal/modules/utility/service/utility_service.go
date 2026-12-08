// Package service: dev helper for producing iam.users.password_hash values
// (e.g. to replace the seed's placeholder hashes). Mounted only when
// ENABLE_UTILITY_ROUTES=true; never in production.
package service

import (
	"golang-template-v3.2/internal/modules/utility/model"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/security"
)

type Service struct{}

func New() *Service { return &Service{} }

func (Service) HashPassword(in model.HashPasswordRequest) (*model.HashPasswordResponse, error) {
	h, err := security.HashPassword(in.Password)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &model.HashPasswordResponse{Hash: h}, nil
}
