package service

import (
	"context"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/catalog/model"
	"golang-template-v3.2/internal/modules/catalog/repository"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/authz"
	"golang-template-v3.2/internal/shared/pagination"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Sites manages site products: which variants each site (or org node)
// carries and may sell. sales.post_sale enforces the same rules, so what
// GET /catalog/locations/:id/products reports as available is exactly what
// the POS can ring up there.
type Sites struct {
	db   *database.DB
	repo repository.SiteRepository
}

func NewSites(db *database.DB) *Sites { return &Sites{db: db, repo: repository.NewSite()} }

// SiteProducts lists every variant with its effective state at a site.
func (s *Sites) SiteProducts(locationID uuid.UUID) func(context.Context, model.SiteProductFilter, pagination.Params) ([]model.SiteProduct, pagination.Meta, error) {
	return func(ctx context.Context, f model.SiteProductFilter, p pagination.Params) ([]model.SiteProduct, pagination.Meta, error) {
		items, meta, err := database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.SiteProduct, error) {
			if _, err := s.repo.LocationOrgUnit(tx, locationID); err != nil {
				return nil, err
			}
			return s.repo.SiteProducts(tx, locationID, f, p)
		})
		if items == nil {
			items = []model.SiteProduct{}
		}
		return items, meta, err
	}
}

// SetAssortments writes overrides for up to 500 variants at one node. A field
// sent as null inherits from the parent node; is_ranged=false de-ranges.
func (s *Sites) SetAssortments(ctx context.Context, in model.SetAssortmentsRequest) (*model.SetAssortmentsResult, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.SetAssortmentsResult, error) {
		node, err := s.node(tx, in.LocationID, in.OrgUnitID)
		if err != nil {
			return nil, err
		}
		if err := authz.RequireAt(ctx, tx, permManage, node); err != nil {
			return nil, err
		}
		seen := map[uuid.UUID]bool{}
		for _, it := range in.Items {
			if seen[it.VariantID] {
				return nil, apperror.BadRequest("variant " + it.VariantID.String() + " is listed twice")
			}
			seen[it.VariantID] = true
			if err := s.repo.UpsertAssortment(tx, node, it); err != nil {
				return nil, err
			}
		}
		return &model.SetAssortmentsResult{OrgUnitID: node, Updated: len(in.Items)}, nil
	})
}

// ResetAssortment clears an override (the node inherits again).
func (s *Sites) ResetAssortment(ctx context.Context, id uuid.UUID, _ struct{}) (map[string]any, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (map[string]any, error) {
		node, err := s.repo.AssortmentOrgUnit(tx, id)
		if err != nil {
			return nil, err
		}
		if err := authz.RequireAt(ctx, tx, permManage, node); err != nil {
			return nil, err
		}
		if err := s.repo.ResetAssortment(tx, id); err != nil {
			return nil, err
		}
		return map[string]any{"id": id, "reset": true}, nil
	})
}

// Assortments lists explicit overrides (by node and/or variant).
func (s *Sites) Assortments(ctx context.Context, f model.AssortmentFilter, p pagination.Params) ([]model.Assortment, pagination.Meta, error) {
	items, meta, err := database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Assortment, error) {
		node := f.OrgUnitID
		if f.LocationID != nil {
			id, err := s.repo.LocationOrgUnit(tx, *f.LocationID)
			if err != nil {
				return nil, err
			}
			node = &id
		}
		return s.repo.ListAssortments(tx, node, f.VariantID, p)
	})
	if items == nil {
		items = []model.Assortment{}
	}
	return items, meta, err
}

// AvailabilityFeed is the POS change feed for one site.
func (s *Sites) AvailabilityFeed(ctx context.Context, locationID uuid.UUID, since int64, limit int) (*model.AvailabilityFeed, error) {
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.AvailabilityFeed, error) {
		if _, err := s.repo.LocationOrgUnit(tx, locationID); err != nil {
			return nil, err
		}
		items, err := s.repo.AvailabilityChanges(tx, locationID, since, limit)
		if err != nil {
			return nil, err
		}
		ranged, err := s.repo.RangedByDefault(tx)
		if err != nil {
			return nil, err
		}
		out := &model.AvailabilityFeed{LocationID: locationID, Items: items, NextCursor: since, RangedByDefault: ranged}
		if out.Items == nil {
			out.Items = []model.AvailabilityChange{}
		}
		for _, it := range items {
			if it.ChangeSeq > out.NextCursor {
				out.NextCursor = it.ChangeSeq
			}
		}
		return out, nil
	})
}

func (s *Sites) TaxCategories(ctx context.Context) ([]model.TaxCategory, error) {
	out, err := database.Read(ctx, s.db, func(tx *gorm.DB) ([]model.TaxCategory, error) { return s.repo.TaxCategories(tx) })
	if out == nil {
		out = []model.TaxCategory{}
	}
	return out, err
}

func (s *Sites) node(tx *gorm.DB, locationID, orgUnitID *uuid.UUID) (uuid.UUID, error) {
	if locationID != nil {
		return s.repo.LocationOrgUnit(tx, *locationID)
	}
	return *orgUnitID, s.repo.OrgUnitExists(tx, *orgUnitID)
}
