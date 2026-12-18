package shelves

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"anthology/internal/catalog"
	"anthology/internal/items"
)

const defaultSlotMargin = 0.02

// CatalogService defines the interface for metadata lookups.
type CatalogService interface {
	Lookup(ctx context.Context, query string, category catalog.Category) ([]catalog.Metadata, error)
}

type ItemReader interface {
	Get(context.Context, uuid.UUID, uuid.UUID) (items.Item, error)
	FindByISBN(context.Context, string, uuid.UUID) (items.Item, error)
	ListByIDs(context.Context, []uuid.UUID, uuid.UUID) ([]items.Item, error)
}
type ScannedBookStore interface {
	FindOrCreateScannedBook(context.Context, string, items.CreateItemInput) (items.Item, bool, error)
}

// Service coordinates layout validation and persistence.
type Service struct {
	repo        Repository
	itemsRepo   ItemReader
	catalogSvc  CatalogService
	itemService ScannedBookStore
}

// NewService wires a shelf service.
func NewService(repo Repository, itemsRepo ItemReader, catalogSvc CatalogService, itemService ScannedBookStore) *Service {
	return &Service{
		repo:        repo,
		itemsRepo:   itemsRepo,
		catalogSvc:  catalogSvc,
		itemService: itemService,
	}
}

// CreateShelfInput captures the fields required to create a shelf.
type CreateShelfInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	PhotoURL    string `json:"photoUrl"`
}

// UpdateLayoutInput wraps the new slots for a shelf layout.
type UpdateLayoutInput struct {
	Slots []LayoutSlotInput `json:"slots"`
}

// CreateShelf creates a shelf with an initial single-slot layout.
func (s *Service) CreateShelf(ctx context.Context, input CreateShelfInput, ownerID uuid.UUID) (ShelfWithLayout, error) {
	if ownerID == (uuid.UUID{}) {
		return ShelfWithLayout{}, fmt.Errorf("%w: ownerID is required", ErrValidation)
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return ShelfWithLayout{}, fmt.Errorf("%w: name is required", ErrValidation)
	}
	photoURL, err := sanitizePhotoURL(input.PhotoURL)
	if err != nil {
		return ShelfWithLayout{}, err
	}
	if photoURL == "" {
		return ShelfWithLayout{}, fmt.Errorf("%w: photoUrl is required", ErrValidation)
	}

	now := time.Now().UTC()
	shelf := Shelf{
		ID:          uuid.New(),
		OwnerID:     ownerID,
		Name:        name,
		Description: strings.TrimSpace(input.Description),
		PhotoURL:    photoURL,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	rows, columns, slots, err := normalizeSlots(ShelfWithLayout{Shelf: shelf}, []LayoutSlotInput{{
		XStartNorm: defaultSlotMargin,
		XEndNorm:   1 - defaultSlotMargin,
		YStartNorm: defaultSlotMargin,
		YEndNorm:   1 - defaultSlotMargin,
	}})
	if err != nil {
		return ShelfWithLayout{}, err
	}
	return s.repo.CreateShelf(ctx, shelf, rows, columns, slots)
}

// ListShelves returns shelf summaries.
func (s *Service) ListShelves(ctx context.Context, ownerID uuid.UUID) ([]ShelfSummary, error) {
	return s.repo.ListShelves(ctx, ownerID)
}

// GetShelf returns a shelf with layout and placements hydrated with item details.
func (s *Service) GetShelf(ctx context.Context, shelfID uuid.UUID, ownerID uuid.UUID) (ShelfWithLayout, error) {
	layout, err := s.repo.GetShelf(ctx, shelfID, ownerID)
	if err != nil {
		return ShelfWithLayout{}, err
	}

	return s.attachItems(ctx, layout, ownerID)
}

// UpdateLayout replaces the layout while keeping stable slot IDs when possible.
func (s *Service) UpdateLayout(ctx context.Context, shelfID uuid.UUID, ownerID uuid.UUID, input UpdateLayoutInput) (ShelfWithLayout, []PlacementWithItem, error) {
	if input.Slots == nil {
		return ShelfWithLayout{}, nil, fmt.Errorf("%w: slots must be an array", ErrValidation)
	}

	defer s.lockPlacementCache()()
	existing, err := s.repo.GetShelf(ctx, shelfID, ownerID)
	if err != nil {
		return ShelfWithLayout{}, nil, err
	}

	normalizedRows, normalizedColumns, normalizedSlots, err := normalizeSlots(existing, input.Slots)
	if err != nil {
		return ShelfWithLayout{}, nil, err
	}

	removedSlotIDs := removedSlots(existing.Slots, normalizedSlots)
	removedIDs := make(map[uuid.UUID]bool, len(removedSlotIDs))
	for _, id := range removedSlotIDs {
		removedIDs[id] = true
	}
	var removed ShelfWithLayout
	for _, placement := range existing.Placements {
		if id := placement.Placement.ShelfSlotID; id != nil && removedIDs[*id] {
			removed.Placements = append(removed.Placements, placement)
		}
	}
	if err := s.repo.SaveLayout(ctx, shelfID, ownerID, slices.Clone(normalizedRows), slices.Clone(normalizedColumns), normalizedSlots, removedSlotIDs); err != nil {
		return ShelfWithLayout{}, nil, err
	}

	hydrated, err := s.GetShelf(ctx, shelfID, ownerID)
	if err != nil {
		return ShelfWithLayout{}, nil, err
	}

	cacheItemIDs := append(itemIDsFromLayout(hydrated), itemIDsFromLayout(removed)...)
	if err := s.updateItemPlacementCache(ctx, hydrated, cacheItemIDs); err != nil {
		return ShelfWithLayout{}, nil, err
	}

	if len(removed.Placements) == 0 {
		return hydrated, nil, nil
	}
	displaced, err := s.attachItems(ctx, removed, ownerID)
	if err != nil {
		return ShelfWithLayout{}, nil, err
	}
	for i := range displaced.Placements {
		displaced.Placements[i].Placement.ShelfSlotID = nil
	}
	return hydrated, displaced.Placements, nil
}
