package service

import (
	"context"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/org/model"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/authz"
	"golang-template-v3.2/internal/shared/pagination"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const permManage = "org.manage"

type Repository interface {
	ListOrgUnits(tx *gorm.DB, status *string) ([]model.OrgUnit, error)
	ListSubtree(tx *gorm.DB, rootID uuid.UUID) ([]model.OrgUnit, error)
	GetOrgUnit(tx *gorm.DB, id uuid.UUID) (*model.OrgUnit, error)
	InsertOrgUnit(tx *gorm.DB, parentID uuid.UUID, unitType, code, name string, ownership *string, attrs []byte) (*model.OrgUnit, error)
	UpdateOrgUnit(tx *gorm.DB, id uuid.UUID, in model.UpdateOrgUnitRequest) (*model.OrgUnit, error)
	MoveOrgUnit(tx *gorm.DB, id, parentID uuid.UUID, version int) (*model.OrgUnit, error)

	InsertLegalEntity(tx *gorm.DB, orgUnitID uuid.UUID, in model.CreateLegalEntityRequest) (*model.LegalEntity, error)
	ListLegalEntities(tx *gorm.DB) ([]model.LegalEntity, error)

	ListLocations(tx *gorm.DB, f model.LocationFilter, p pagination.Params) ([]model.Location, error)
	GetLocation(tx *gorm.DB, id uuid.UUID) (*model.Location, error)
	InsertLocation(tx *gorm.DB, orgUnitID uuid.UUID, in model.CreateLocationRequest) (*model.Location, error)
	UpdateLocation(tx *gorm.DB, id uuid.UUID, in model.UpdateLocationRequest) (*model.Location, error)

	ListTerminals(tx *gorm.DB, locationID uuid.UUID) ([]model.Terminal, error)
	GetTerminal(tx *gorm.DB, id uuid.UUID) (*model.Terminal, error)
	InsertTerminal(tx *gorm.DB, locationID uuid.UUID, in model.CreateTerminalRequest) (*model.Terminal, error)
	EnsureTerminalSequences(tx *gorm.DB, terminalID uuid.UUID) error
	UpdateTerminal(tx *gorm.DB, id uuid.UUID, in model.UpdateTerminalRequest) (*model.Terminal, error)

	ListSequences(tx *gorm.DB) ([]model.DocumentSequence, error)
	InsertSequence(tx *gorm.DB, in model.CreateSequenceRequest) (*model.DocumentSequence, error)
	NextDocumentNumber(tx *gorm.DB, sequenceID uuid.UUID) (string, error)
	ReserveBlock(tx *gorm.DB, sequenceID, terminalID uuid.UUID, size int) (*model.SequenceBlock, error)
	ListBlocks(tx *gorm.DB, terminalID uuid.UUID, status *string) ([]model.SequenceBlock, error)
}

type Service struct {
	db   *database.DB
	repo Repository
}

func New(db *database.DB, repo Repository) *Service { return &Service{db: db, repo: repo} }

// ------------------------------------------------------------- org units --

func (s *Service) ListOrgUnits(ctx context.Context, status *string, root *uuid.UUID) (out []model.OrgUnit, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		if root != nil {
			out, err = s.repo.ListSubtree(tx, *root)
		} else {
			out, err = s.repo.ListOrgUnits(tx, status)
		}
		return err
	})
	return orEmpty(out), err
}

func (s *Service) GetOrgUnit(ctx context.Context, id uuid.UUID) (out *model.OrgUnit, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.GetOrgUnit(tx, id)
		return err
	})
	return
}

func (s *Service) CreateOrgUnit(ctx context.Context, in model.CreateOrgUnitRequest) (out *model.OrgUnit, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		if err := authz.RequireAt(ctx, tx, permManage, in.ParentID); err != nil {
			return err
		}
		out, err = s.repo.InsertOrgUnit(tx, in.ParentID, in.UnitType, in.Code, in.Name, in.OwnershipType, in.Attributes)
		return err
	})
	return
}

func (s *Service) UpdateOrgUnit(ctx context.Context, id uuid.UUID, in model.UpdateOrgUnitRequest) (out *model.OrgUnit, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		if err := authz.RequireAt(ctx, tx, permManage, id); err != nil {
			return err
		}
		out, err = s.repo.UpdateOrgUnit(tx, id, in)
		return err
	})
	return
}

// MoveOrgUnit needs org.manage on both the node and its new parent.
func (s *Service) MoveOrgUnit(ctx context.Context, id uuid.UUID, in model.MoveOrgUnitRequest) (out *model.OrgUnit, err error) {
	if id == in.ParentID {
		return nil, apperror.BusinessRule("a node cannot be its own parent")
	}
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		for _, node := range []uuid.UUID{id, in.ParentID} {
			if err := authz.RequireAt(ctx, tx, permManage, node); err != nil {
				return err
			}
		}
		out, err = s.repo.MoveOrgUnit(tx, id, in.ParentID, in.Version)
		return err
	})
	return
}

// --------------------------------------------------------- legal entities --

func (s *Service) CreateLegalEntity(ctx context.Context, in model.CreateLegalEntityRequest) (*model.LegalEntityResponse, error) {
	var out model.LegalEntityResponse
	err := s.db.Tx(ctx, func(tx *gorm.DB) error {
		if err := authz.RequireAt(ctx, tx, permManage, in.ParentID); err != nil {
			return err
		}
		unit, err := s.repo.InsertOrgUnit(tx, in.ParentID, "legal_entity", in.Code, in.RegisteredName, in.OwnershipType, nil)
		if err != nil {
			return err
		}
		le, err := s.repo.InsertLegalEntity(tx, unit.ID, in)
		if err != nil {
			return err
		}
		out = model.LegalEntityResponse{OrgUnit: *unit, LegalEntity: *le}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) ListLegalEntities(ctx context.Context) (out []model.LegalEntity, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListLegalEntities(tx)
		return err
	})
	return orEmpty(out), err
}

// -------------------------------------------------------------- locations --

func (s *Service) ListLocations(ctx context.Context, f model.LocationFilter, p pagination.Params) ([]model.Location, pagination.Meta, error) {
	var rows []model.Location
	err := s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		var err error
		rows, err = s.repo.ListLocations(tx, f, p)
		return err
	})
	if err != nil {
		return nil, pagination.Meta{}, err
	}
	items, meta := pagination.Trim(rows, p)
	return items, meta, nil
}

func (s *Service) GetLocation(ctx context.Context, id uuid.UUID) (out *model.Location, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.GetLocation(tx, id)
		return err
	})
	return
}

func (s *Service) CreateLocation(ctx context.Context, in model.CreateLocationRequest) (out *model.Location, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		if err := authz.RequireAt(ctx, tx, permManage, in.ParentID); err != nil {
			return err
		}
		unit, err := s.repo.InsertOrgUnit(tx, in.ParentID, "location", in.Code, in.Name, nil, nil)
		if err != nil {
			return err
		}
		out, err = s.repo.InsertLocation(tx, unit.ID, in)
		return err
	})
	return
}

func (s *Service) UpdateLocation(ctx context.Context, id uuid.UUID, in model.UpdateLocationRequest) (out *model.Location, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		loc, err := s.repo.GetLocation(tx, id)
		if err != nil {
			return err
		}
		if err := authz.RequireAt(ctx, tx, permManage, loc.OrgUnitID); err != nil {
			return err
		}
		out, err = s.repo.UpdateLocation(tx, id, in)
		return err
	})
	return
}

// -------------------------------------------------------------- terminals --

func (s *Service) ListTerminals(ctx context.Context, locationID uuid.UUID) (out []model.Terminal, err error) {
	if err := authz.RequireLocation(ctx, locationID); err != nil {
		return nil, err
	}
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListTerminals(tx, locationID)
		return err
	})
	return orEmpty(out), err
}

func (s *Service) CreateTerminal(ctx context.Context, locationID uuid.UUID, in model.CreateTerminalRequest) (out *model.Terminal, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		loc, err := s.repo.GetLocation(tx, locationID) // also enforces location scope
		if err != nil {
			return err
		}
		if err := authz.RequireAt(ctx, tx, permManage, loc.OrgUnitID); err != nil {
			return err
		}
		if out, err = s.repo.InsertTerminal(tx, locationID, in); err != nil {
			return err
		}
		// receipt + return numbering for the new terminal (idempotent)
		return s.repo.EnsureTerminalSequences(tx, out.ID)
	})
	return
}

func (s *Service) UpdateTerminal(ctx context.Context, id uuid.UUID, in model.UpdateTerminalRequest) (out *model.Terminal, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		t, err := s.repo.GetTerminal(tx, id)
		if err != nil {
			return err
		}
		loc, err := s.repo.GetLocation(tx, t.LocationID)
		if err != nil {
			return err
		}
		if err := authz.RequireAt(ctx, tx, permManage, loc.OrgUnitID); err != nil {
			return err
		}
		out, err = s.repo.UpdateTerminal(tx, id, in)
		return err
	})
	return
}

// ----------------------------------------------------- document numbering --

func (s *Service) ListSequences(ctx context.Context) (out []model.DocumentSequence, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListSequences(tx)
		return err
	})
	return orEmpty(out), err
}

func (s *Service) CreateSequence(ctx context.Context, in model.CreateSequenceRequest) (out *model.DocumentSequence, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.InsertSequence(tx, in)
		return err
	})
	return
}

// ReserveBlock hands a terminal a contiguous receipt-number range for offline
// selling (org.reserve_sequence_block). The terminal must be in scope.
func (s *Service) ReserveBlock(ctx context.Context, sequenceID uuid.UUID, in model.ReserveBlockRequest) (out *model.SequenceBlock, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		t, err := s.repo.GetTerminal(tx, in.TerminalID)
		if err != nil {
			return err
		}
		if err := authz.RequireLocation(ctx, t.LocationID); err != nil {
			return err
		}
		if t.Status != "active" {
			return apperror.BusinessRule("terminal is " + t.Status + "; only active terminals can reserve numbers")
		}
		out, err = s.repo.ReserveBlock(tx, sequenceID, in.TerminalID, in.Size)
		return err
	})
	return
}

func (s *Service) ListBlocks(ctx context.Context, terminalID uuid.UUID, status *string) (out []model.SequenceBlock, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		t, err := s.repo.GetTerminal(tx, terminalID)
		if err != nil {
			return err
		}
		if err := authz.RequireLocation(ctx, t.LocationID); err != nil {
			return err
		}
		out, err = s.repo.ListBlocks(tx, terminalID, status)
		return err
	})
	return orEmpty(out), err
}

// NextDocumentNumberTx issues the next gapless number INSIDE the caller's
// transaction. Sales/purchasing services call it while inserting the document
// so a rollback also returns the number. There is deliberately no HTTP route.
func (s *Service) NextDocumentNumberTx(tx *gorm.DB, sequenceID uuid.UUID) (string, error) {
	return s.repo.NextDocumentNumber(tx, sequenceID)
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
