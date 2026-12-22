package shelves

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"anthology/internal/catalog"
	"anthology/internal/items"
)

// AssignItem assigns an item to a slot, clearing any previous placement on the shelf.
func (s *Service) AssignItem(ctx context.Context, shelfID, slotID, itemID uuid.UUID, ownerID uuid.UUID) (ShelfWithLayout, error) {
	return s.assignItem(ctx, shelfID, slotID, itemID, ownerID, MoveToSlot)
}

// PlaceUnshelvedItem refuses to move a book placed since the unshelved list loaded.
func (s *Service) PlaceUnshelvedItem(ctx context.Context, shelfID, slotID, itemID, ownerID uuid.UUID) (ShelfWithLayout, error) {
	return s.assignItem(ctx, shelfID, slotID, itemID, ownerID, PlaceIfUnshelved)
}

func (s *Service) assignItem(ctx context.Context, shelfID, slotID, itemID, ownerID uuid.UUID, mode PlacementMode) (ShelfWithLayout, error) {
	if _, err := s.itemsRepo.Get(ctx, itemID, ownerID); err != nil {
		return ShelfWithLayout{}, err
	}

	defer s.lockPlacementCache()()
	if _, err := s.repo.AssignItemToSlot(ctx, shelfID, ownerID, slotID, itemID, mode); err != nil {
		return ShelfWithLayout{}, err
	}
	return s.refreshPlacement(ctx, shelfID, itemID, ownerID)
}

// RemoveItem removes an item from a slot, leaving it unplaced on the shelf.
func (s *Service) RemoveItem(ctx context.Context, shelfID, slotID, itemID, ownerID uuid.UUID, expected *uuid.UUID) (ShelfWithLayout, error) {
	defer s.lockPlacementCache()()
	if err := s.repo.RemoveItemFromSlot(ctx, shelfID, ownerID, slotID, itemID, expected); err != nil {
		return ShelfWithLayout{}, err
	}

	return s.refreshPlacement(ctx, shelfID, itemID, ownerID)
}

func (s *Service) refreshPlacement(ctx context.Context, shelfID, itemID, ownerID uuid.UUID) (ShelfWithLayout, error) {
	hydrated, err := s.GetShelf(ctx, shelfID, ownerID)
	if err != nil {
		return ShelfWithLayout{}, err
	}
	if err := s.updateItemPlacementCache(ctx, hydrated, []uuid.UUID{itemID}); err != nil {
		return ShelfWithLayout{}, err
	}

	return hydrated, nil
}

// ScanAndAssign scans an ISBN, creates the item if needed, and assigns it to a slot.
func (s *Service) ScanAndAssign(ctx context.Context, shelfID, slotID uuid.UUID, isbn string, ownerID uuid.UUID) (ScanAndAssignResult, error) {
	isbn = strings.TrimSpace(isbn)
	if isbn == "" {
		return ScanAndAssignResult{}, fmt.Errorf("%w: isbn is required", ErrValidation)
	}
	isbn = catalog.NormalizeISBN(isbn)
	if isbn == "" {
		return ScanAndAssignResult{}, fmt.Errorf("%w: isbn must be an ISBN-10 or ISBN-13", ErrValidation)
	}

	if err := s.repo.CheckSlot(ctx, shelfID, ownerID, slotID); err != nil {
		return ScanAndAssignResult{}, err
	}

	book, err := s.itemsRepo.FindByISBN(ctx, isbn, ownerID)
	mode := MoveToSlot
	created := false
	if errors.Is(err, items.ErrNotFound) {
		metadata, lookupErr := s.catalogSvc.Lookup(ctx, isbn, catalog.CategoryBook)
		if lookupErr != nil {
			if errors.Is(lookupErr, catalog.ErrNotFound) || errors.Is(lookupErr, catalog.ErrInvalidQuery) {
				return ScanAndAssignResult{}, ErrISBNNotFound
			}
			return ScanAndAssignResult{}, fmt.Errorf("failed to lookup ISBN: %w", lookupErr)
		}

		// Exact lookups supply the scanned ISBN. Keyword fallbacks must
		// independently identify the edition before we save a match.
		match := slices.IndexFunc(metadata, func(m catalog.Metadata) bool {
			return items.MatchesScannedISBN(isbn, m.ISBN13, m.ISBN10)
		})
		if match < 0 {
			return ScanAndAssignResult{}, ErrISBNNotFound
		}
		meta := metadata[match]
		if len(isbn) == 10 {
			meta.ISBN10 = isbn
		} else {
			meta.ISBN13 = isbn
		}

		createInput := items.CreateItemInput{
			OwnerID:        ownerID,
			Title:          meta.Title,
			Creator:        meta.Creator,
			ItemType:       items.ItemType(meta.ItemType),
			ReleaseYear:    meta.ReleaseYear,
			PageCount:      meta.PageCount,
			ISBN13:         meta.ISBN13,
			ISBN10:         meta.ISBN10,
			Description:    meta.Description,
			CoverImage:     meta.CoverImage,
			Notes:          meta.Notes,
			Genre:          items.Genre(meta.Genre),
			RetailPriceUsd: meta.RetailPriceUsd,
			GoogleVolumeId: meta.GoogleVolumeId,
		}

		book, created, err = s.itemService.FindOrCreateScannedBook(ctx, isbn, createInput)
		// A book added by someone else during lookup may have been displaced
		// by a layout edit. An empty placement is not permission to move it.
		mode = ConfirmSlot
		if created {
			mode = PlaceIfUnassigned
		}
	} else if inSlot(book, shelfID, slotID) {
		mode = ConfirmSlot
	}
	if err != nil {
		return ScanAndAssignResult{}, err
	}
	itemID := book.ID
	defer s.lockPlacementCache()()
	changed, err := s.repo.AssignItemToSlot(ctx, shelfID, ownerID, slotID, itemID, mode)
	if err != nil {
		return ScanAndAssignResult{}, err
	}
	status := ScanStatusMoved
	if !changed {
		status = ScanStatusPresent
	} else if created {
		status = ScanStatusCreated
	}
	// PostgreSQL reads placements directly. Only the in-memory cache needs a refresh.
	if _, ok := s.itemsRepo.(placementCacheUpdater); ok && mode != ConfirmSlot {
		layout, err := s.repo.GetShelf(ctx, shelfID, ownerID)
		if err != nil {
			return ScanAndAssignResult{}, err
		}
		if err := s.updateItemPlacementCache(ctx, layout, []uuid.UUID{itemID}); err != nil {
			return ScanAndAssignResult{}, err
		}
	}

	// A later move can commit between assignment and loading the response.
	finalItem, err := s.itemsRepo.Get(ctx, itemID, ownerID)
	if err != nil {
		return ScanAndAssignResult{}, err
	}

	if !inSlot(finalItem, shelfID, slotID) {
		return ScanAndAssignResult{}, ErrPlacementChanged
	}
	return ScanAndAssignResult{Item: finalItem, Status: status}, nil
}

func inSlot(book items.Item, shelfID, slotID uuid.UUID) bool {
	place := book.ShelfPlacement
	return place != nil && place.ShelfID == shelfID && place.SlotID == slotID
}
