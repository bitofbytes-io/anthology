package shelves

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"anthology/internal/items"
	"anthology/internal/platform/testdb"
)

func newShelfFixture(t *testing.T, lookup CatalogService) (*Service, ShelfWithLayout, *items.PostgresRepository) {
	t.Helper()
	db := testdb.Open(t)
	itemRepo := items.NewPostgresRepository(db)
	svc := NewService(NewPostgresRepository(db), itemRepo, lookup, items.NewService(itemRepo))
	return svc, createTestShelf(t, svc, testdb.CreateOwner(t, db)), itemRepo
}

func createTestBook(t *testing.T, repo items.Repository, owner uuid.UUID, title, isbn string) items.Item {
	t.Helper()
	book, err := items.NewService(repo).Create(t.Context(), items.CreateItemInput{
		OwnerID: owner, Title: title, ItemType: items.ItemTypeBook, ISBN13: isbn,
	})
	if err != nil {
		t.Fatal(err)
	}
	return book
}

func createTestShelf(t *testing.T, svc *Service, ownerID uuid.UUID) ShelfWithLayout {
	t.Helper()
	created, err := svc.CreateShelf(t.Context(), CreateShelfInput{Name: "Shelf", PhotoURL: "https://example.com/shelf.jpg"}, ownerID)
	if err != nil {
		t.Fatalf("create shelf: %v", err)
	}
	if len(created.Slots) != 1 {
		t.Fatalf("expected a single default slot, got %d", len(created.Slots))
	}
	return created
}

func seedUnplaced(t *testing.T, svc *Service, slot ShelfSlot, book items.Item) {
	t.Helper()
	if _, err := svc.AssignItem(t.Context(), slot.ShelfID, slot.ID, book.ID, book.OwnerID); err != nil {
		t.Fatalf("assign item: %v", err)
	}
	if _, err := svc.RemoveItem(t.Context(), slot.ShelfID, slot.ID, book.ID, book.OwnerID, nil); err != nil {
		t.Fatalf("remove item: %v", err)
	}
}

func TestUpdateLayoutReturnsOnlyDisplacedItems(t *testing.T) {
	ctx := t.Context()
	svc, shelf, itemsRepo := newShelfFixture(t, nil)
	owner := shelf.Shelf.OwnerID
	displacedItem := createTestBook(t, itemsRepo, owner, "Placed Book", "")
	preexistingUnplaced := createTestBook(t, itemsRepo, owner, "Already Unplaced", "")
	shelfID := shelf.Shelf.ID
	left := LayoutSlotInput{SlotID: &shelf.Slots[0].ID, XEndNorm: 0.5, YEndNorm: 1}
	right := LayoutSlotInput{ColIndex: 1, XStartNorm: 0.5, XEndNorm: 1, YEndNorm: 1}
	layout, _, err := svc.UpdateLayout(ctx, shelfID, owner, UpdateLayoutInput{Slots: []LayoutSlotInput{left, right}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AssignItem(ctx, shelfID, layout.Slots[1].ID, displacedItem.ID, owner); err != nil {
		t.Fatalf("assign displaced item: %v", err)
	}
	seedUnplaced(t, svc, layout.Slots[0], preexistingUnplaced)

	updated, displaced, err := svc.UpdateLayout(ctx, shelfID, owner, UpdateLayoutInput{Slots: []LayoutSlotInput{left}})
	if err != nil {
		t.Fatalf("update layout: %v", err)
	}

	if len(displaced) != 1 {
		t.Fatalf("expected 1 displaced item, got %d", len(displaced))
	}
	if displaced[0].Item.ID != displacedItem.ID {
		t.Fatalf("expected displaced item %s, got %s", displacedItem.ID, displaced[0].Item.ID)
	}

	if len(updated.Unplaced) != 1 || updated.Unplaced[0].Item.ID != preexistingUnplaced.ID {
		t.Fatal("only the preexisting unplaced item should remain on the shelf")
	}
	item, err := itemsRepo.Get(ctx, displacedItem.ID, owner)
	if err != nil || item.ShelfPlacement != nil {
		t.Fatalf("displaced book should remain in library without a placement: %+v, %v", item, err)
	}
}

func TestAssignItemUpdatesItemPlacement(t *testing.T) {
	ctx := t.Context()
	svc, shelf, itemsRepo := newShelfFixture(t, nil)
	owner := shelf.Shelf.OwnerID
	item := createTestBook(t, itemsRepo, owner, "Book", "")
	shelfID, slot := shelf.Shelf.ID, shelf.Slots[0]

	assigned, err := svc.AssignItem(ctx, shelfID, slot.ID, item.ID, owner)
	if err != nil {
		t.Fatalf("assign item: %v", err)
	}

	stored, err := itemsRepo.Get(ctx, item.ID, owner)
	if err != nil {
		t.Fatalf("get item: %v", err)
	}
	if stored.ShelfPlacement == nil {
		t.Fatalf("expected shelf placement to be set")
	}
	if stored.ShelfPlacement.ShelfID != shelfID || stored.ShelfPlacement.SlotID != slot.ID {
		t.Fatalf("shelf placement not updated")
	}
	if stored.ShelfPlacement.RowIndex != slot.RowIndex || stored.ShelfPlacement.ColIndex != slot.ColIndex {
		t.Fatalf("expected row/col to match slot")
	}

	if _, err := svc.RemoveItem(ctx, shelfID, slot.ID, item.ID, owner, &assigned.Placements[0].Placement.ID); err != nil {
		t.Fatalf("remove item: %v", err)
	}
	stored, err = itemsRepo.Get(ctx, item.ID, owner)
	if err != nil {
		t.Fatalf("get item after remove: %v", err)
	}
	if stored.ShelfPlacement != nil {
		t.Fatalf("expected shelf placement to be cleared after removal")
	}
}

func TestUpdateLayoutRejectsInvalidSlotIDs(t *testing.T) {
	svc, shelf, _ := newShelfFixture(t, nil)
	owner := shelf.Shelf.OwnerID
	id := shelf.Slots[0].ID
	foreign := uuid.New()
	for name, slots := range map[string][]LayoutSlotInput{
		"foreign":     {{SlotID: &foreign, XEndNorm: 1, YEndNorm: 1}},
		"duplicate":   {{SlotID: &id, XEndNorm: 1, YEndNorm: 1}, {SlotID: &id, ColIndex: 1, XEndNorm: 1, YEndNorm: 1}},
		"new with ID": {{NewSlot: true, SlotID: &id, XEndNorm: 1, YEndNorm: 1}},
	} {
		_, _, err := svc.UpdateLayout(t.Context(), shelf.Shelf.ID, owner, UpdateLayoutInput{Slots: slots})
		if !errors.Is(err, ErrValidation) {
			t.Errorf("%s: expected ErrValidation, got %v", name, err)
		}
	}
}

func TestLegacyAndNewSlotIdentity(t *testing.T) {
	svc, shelf, _ := newShelfFixture(t, nil)
	owner := shelf.Shelf.OwnerID
	for _, isNew := range []bool{false, true} {
		input := UpdateLayoutInput{Slots: []LayoutSlotInput{{NewSlot: isNew, XEndNorm: 1, YEndNorm: 1}}}
		updated, _, err := svc.UpdateLayout(t.Context(), shelf.Shelf.ID, owner, input)
		if err != nil {
			t.Fatal(err)
		}
		changed := updated.Slots[0].ID != shelf.Slots[0].ID
		if changed != isNew {
			t.Fatalf("newSlot=%v should preserve legacy identity only when false", isNew)
		}
	}
}
