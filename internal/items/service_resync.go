package items

import (
	"context"
	"errors"
	"fmt"
	"time"

	"anthology/internal/catalog"

	"github.com/google/uuid"
)

// resyncAttempts bounds how often ResyncMetadata repeats a lookup because a
// concurrent edit changed the item's identifiers before the result was saved.
const resyncAttempts = 3

// errResyncStale reports that the item's identifiers changed while its
// metadata was being looked up, so the result describes a different book.
var errResyncStale = errors.New("item identifiers changed during metadata lookup")

// ResyncMetadata refreshes an item's metadata from Google Books.
// Uses googleVolumeId if available, otherwise falls back to ISBN lookup.
// Only updates fields that Google provides (genre, retailPriceUsd, googleVolumeId).
// Does NOT overwrite user-entered fields like format and rating.
func (s *Service) ResyncMetadata(ctx context.Context, id uuid.UUID, ownerID uuid.UUID, catalogSvc *catalog.Service) (Item, error) {
	for range resyncAttempts {
		existing, err := s.repo.Get(ctx, id, ownerID)
		if err != nil {
			return Item{}, err
		}
		if existing.ItemType != ItemTypeBook {
			return Item{}, validationErr("re-sync is only available for books")
		}

		metadata, err := lookupResyncMetadata(ctx, existing, catalogSvc)
		if err != nil {
			return Item{}, err
		}

		// Apply the refreshed metadata to the item as stored now, so edits made
		// during the lookup are kept. If those edits made the item a non-book or
		// changed which book it identifies, the metadata no longer applies.
		item, err := s.repo.Update(ctx, id, ownerID, func(item *Item) error {
			if item.ItemType != ItemTypeBook {
				return validationErr("re-sync is only available for books")
			}
			if item.GoogleVolumeId != existing.GoogleVolumeId || item.ISBN13 != existing.ISBN13 || item.ISBN10 != existing.ISBN10 {
				return errResyncStale
			}
			applyResyncMetadata(item, metadata)
			return nil
		})
		if !errors.Is(err, errResyncStale) {
			return item, err
		}
	}
	return Item{}, validationErr("item changed during re-sync; try again")
}

// lookupResyncMetadata fetches Google Books metadata for item, preferring its
// volume ID and falling back to its ISBN.
func lookupResyncMetadata(ctx context.Context, item Item, catalogSvc *catalog.Service) (catalog.Metadata, error) {
	var metadata catalog.Metadata

	// Prefer volume ID for precise lookup
	if item.GoogleVolumeId != "" {
		var err error
		metadata, err = catalogSvc.LookupByVolumeID(ctx, item.GoogleVolumeId)
		if err != nil && !errors.Is(err, catalog.ErrNotFound) {
			return catalog.Metadata{}, fmt.Errorf("lookup by volume ID: %w", err)
		}
	}

	// Fall back to ISBN if volume ID lookup failed or wasn't available
	if metadata.Title == "" {
		query := item.ISBN13
		if query == "" {
			query = item.ISBN10
		}
		if query == "" {
			return catalog.Metadata{}, validationErr("no googleVolumeId or ISBN available for re-sync")
		}

		results, err := catalogSvc.Lookup(ctx, query, catalog.CategoryBook)
		if err != nil {
			if errors.Is(err, catalog.ErrNotFound) {
				return catalog.Metadata{}, validationErr("no metadata found for this item")
			}
			return catalog.Metadata{}, fmt.Errorf("lookup by ISBN: %w", err)
		}
		if len(results) == 0 {
			return catalog.Metadata{}, validationErr("no metadata found for this item")
		}
		metadata = results[0]
	}
	return metadata, nil
}

// applyResyncMetadata copies Google-provided fields from metadata onto item.
func applyResyncMetadata(item *Item, metadata catalog.Metadata) {
	// Apply refreshed metadata - only update Google-provided fields
	if metadata.GoogleVolumeId != "" {
		item.GoogleVolumeId = metadata.GoogleVolumeId
	}
	if metadata.Genre != "" {
		item.Genre = normalizeGenre(Genre(metadata.Genre))
	}
	if metadata.RetailPriceUsd != nil {
		item.RetailPriceUsd = metadata.RetailPriceUsd
	}

	// Also refresh standard fields if they were empty and Google provides them
	if item.CoverImage == "" && metadata.CoverImage != "" {
		item.CoverImage = metadata.CoverImage
	}
	if item.Description == "" && metadata.Description != "" {
		item.Description = metadata.Description
	}

	item.UpdatedAt = time.Now().UTC()
}
