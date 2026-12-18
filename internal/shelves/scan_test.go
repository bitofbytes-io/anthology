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

type readOnlyPlacementCache struct{ *items.InMemoryRepository }

func (readOnlyPlacementCache) UpdateShelfPlacement(context.Context, uuid.UUID, *items.ShelfPlacement) error {
	return errors.New("a confirmation must not publish another placement snapshot")
}

func TestScanAndAssignMatchesExistingBookAcrossISBNForms(t *testing.T) {
	now := time.Now().UTC()
	book := items.Item{ID: uuid.New(), OwnerID: testOwnerID, Title: "Owned", ItemType: items.ItemTypeBook, ISBN13: "9780306406157", CreatedAt: now, UpdatedAt: now}
	lookup := &catalogStub{}
	repo := items.NewInMemoryRepository([]items.Item{book})
	svc, shelf := newShelfFixture(t, repo, lookup)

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
	// Simulate a stale initial read while the destination already contains the book.
	if err := repo.UpdateShelfPlacement(t.Context(), book.ID, nil); err != nil {
		t.Fatal(err)
	}
	again, err := svc.ScanAndAssign(t.Context(), shelf.Shelf.ID, shelf.Slots[0].ID, book.ISBN13, testOwnerID)
	if err != nil || again.Status != ScanStatusPresent || again.Item.ShelfPlacement == nil {
		t.Fatalf("repeat scan: %+v, %v", again, err)
	}
	svc.itemsRepo = readOnlyPlacementCache{repo}
	confirmed, err := svc.ScanAndAssign(t.Context(), shelf.Shelf.ID, shelf.Slots[0].ID, book.ISBN13, testOwnerID)
	if err != nil || confirmed.Status != ScanStatusPresent {
		t.Fatalf("read-only confirmation: %+v, %v", confirmed, err)
	}
	// The opposite stale read must not re-shelve a removed book.
	if err := svc.repo.RemoveItemFromSlot(t.Context(), shelf.Shelf.ID, testOwnerID, shelf.Slots[0].ID, book.ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ScanAndAssign(t.Context(), shelf.Shelf.ID, shelf.Slots[0].ID, book.ISBN13, testOwnerID); !errors.Is(err, ErrPlacementChanged) {
		t.Fatalf("stale same-slot scan: %v, want placement conflict", err)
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

func TestScanChecksBothCatalogIdentifiers(t *testing.T) {
	for _, tc := range []struct {
		scan, isbn13, isbn10 string
		wantErr              error
	}{
		{"9780306406157", "", "", ErrISBNNotFound},
		{"9780306406157", "9780000000002", "", ErrISBNNotFound},
		{"9780306406157", "", "0000000000", ErrISBNNotFound},
		{"0306406152", "9780000000002", "0306406152", ErrISBNNotFound},
		{"9780306406157", "", "0-306-40615-2", nil},
		{"0306406152", "9780306406157", "", nil},
	} {
		lookup := &catalogStub{metadata: []catalog.Metadata{{Title: "Catalog book", ISBN13: tc.isbn13, ISBN10: tc.isbn10, ItemType: "book"}}}
		repo := items.NewInMemoryRepository(nil)
		svc, shelf := newShelfFixture(t, repo, lookup)
		result, err := svc.ScanAndAssign(t.Context(), shelf.Shelf.ID, shelf.Slots[0].ID, tc.scan, testOwnerID)
		if !errors.Is(err, tc.wantErr) {
			t.Fatalf("scan %+v: got %v, want %v", tc, err, tc.wantErr)
		}
		if err == nil && (result.Status != ScanStatusCreated || result.Item.ISBN13 == "" || result.Item.ISBN10 == "") {
			t.Fatalf("scan %+v: missing identifier on created book", tc)
		}
		if err != nil {
			books, listErr := repo.List(t.Context(), items.ListOptions{OwnerID: testOwnerID})
			if listErr != nil || len(books) != 0 {
				t.Fatalf("scan %+v: unexpected library after rejection: %d books, %v", tc, len(books), listErr)
			}
		}
	}
}
