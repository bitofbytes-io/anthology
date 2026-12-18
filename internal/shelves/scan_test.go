package shelves

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"anthology/internal/catalog"
	"anthology/internal/items"
)

type catalogStub struct {
	calls    int
	metadata []catalog.Metadata
}

func (c *catalogStub) Lookup(context.Context, string, catalog.Category) ([]catalog.Metadata, error) {
	c.calls++
	return c.metadata, nil
}

func TestScanAndAssignMatchesExistingBookAcrossISBNForms(t *testing.T) {
	now := time.Now().UTC()
	book := items.Item{ID: uuid.New(), OwnerID: testOwnerID, Title: "Owned", ItemType: items.ItemTypeBook, ISBN13: "9780306406157", CreatedAt: now, UpdatedAt: now}
	lookup := &catalogStub{}
	svc, shelf := newShelfFixture(t, items.NewInMemoryRepository([]items.Item{book}), lookup)

	result, err := svc.ScanAndAssign(t.Context(), shelf.Shelf.ID, shelf.Slots[0].ID, "0-306-40615-2", testOwnerID)
	if err != nil {
		t.Fatalf("ScanAndAssign: %v", err)
	}
	if result.Item.ID != book.ID || result.Status != ScanStatusMoved {
		t.Fatalf("got item %s status %s; want existing %s moved", result.Item.ID, result.Status, book.ID)
	}
	if placement := result.Item.ShelfPlacement; placement == nil || placement.SlotID != shelf.Slots[0].ID {
		t.Fatalf("scanned book missing placement in target slot: %+v", placement)
	}
	if lookup.calls != 0 {
		t.Fatalf("expected no catalog lookup for an owned book, got %d", lookup.calls)
	}
}

func TestScanAndAssignRejectsNonISBN(t *testing.T) {
	lookup := &catalogStub{}
	svc, shelf := newShelfFixture(t, items.NewInMemoryRepository(nil), lookup)

	_, err := svc.ScanAndAssign(t.Context(), shelf.Shelf.ID, shelf.Slots[0].ID, "012345678905", testOwnerID)
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for a UPC, got %v", err)
	}
	if lookup.calls != 0 {
		t.Fatalf("expected no catalog lookup for an invalid ISBN, got %d", lookup.calls)
	}
}

func TestScanRejectsConflictingCatalogISBN(t *testing.T) {
	lookup := &catalogStub{metadata: []catalog.Metadata{{Title: "Other edition", ISBN13: "9780000000002", ItemType: "book"}}}
	svc, shelf := newShelfFixture(t, items.NewInMemoryRepository(nil), lookup)
	_, err := svc.ScanAndAssign(t.Context(), shelf.Shelf.ID, shelf.Slots[0].ID, "9780306406157", testOwnerID)
	if !errors.Is(err, ErrISBNNotFound) {
		t.Fatalf("conflicting edition: got %v, want ErrISBNNotFound", err)
	}
}
