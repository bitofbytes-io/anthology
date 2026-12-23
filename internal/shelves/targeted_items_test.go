package shelves

import (
	"context"
	"testing"

	"anthology/internal/items"
)

// libraryScanGuard fails the test if the shelf service loads the owner's whole
// library instead of fetching only the items it needs.
type libraryScanGuard struct {
	*items.PostgresRepository
	t *testing.T
}

func (g libraryScanGuard) List(context.Context, items.ListOptions) ([]items.Item, error) {
	g.t.Helper()
	g.t.Fatal("shelf service must not list the whole library")
	return nil, nil
}

func TestShelfOperationsFetchOnlyNeededItems(t *testing.T) {
	ctx := context.Background()
	svc, shelf, repo := newShelfFixture(t, nil)
	owner := shelf.Shelf.OwnerID
	placed := createTestBook(t, repo, owner, "Placed", "")
	scanned := createTestBook(t, repo, owner, "Scanned", "978-0-00-000000-1")
	createTestBook(t, repo, owner, "Elsewhere", "")
	guard := libraryScanGuard{PostgresRepository: repo, t: t}
	svc.itemsRepo = guard
	svc.itemService = items.NewService(guard)
	shelfID, slotID := shelf.Shelf.ID, shelf.Slots[0].ID

	assigned, err := svc.AssignItem(ctx, shelfID, slotID, placed.ID, owner)
	if err != nil {
		t.Fatalf("assign item: %v", err)
	}
	if len(assigned.Placements) != 1 || assigned.Placements[0].Item.Title != "Placed" {
		t.Fatalf("unexpected placements after assign: %+v", assigned.Placements)
	}

	// The catalog service is nil, so this only succeeds if the existing item is
	// found by its normalized ISBN.
	result, err := svc.ScanAndAssign(ctx, shelfID, slotID, "9780000000001", owner)
	if err != nil {
		t.Fatalf("scan and assign: %v", err)
	}
	if result.Item.ID != scanned.ID || result.Status != ScanStatusMoved {
		t.Fatalf("expected existing item to be moved, got %+v", result)
	}

	got, err := svc.GetShelf(ctx, shelfID, owner)
	if err != nil {
		t.Fatalf("get shelf: %v", err)
	}
	titles := map[string]bool{}
	for _, placement := range got.Placements {
		titles[placement.Item.Title] = true
	}
	if len(got.Placements) != 2 || !titles["Placed"] || !titles["Scanned"] || titles["Elsewhere"] {
		t.Fatalf("unexpected placements: %+v", got.Placements)
	}
}
