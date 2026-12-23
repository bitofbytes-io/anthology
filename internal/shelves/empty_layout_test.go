package shelves

import (
	"context"
	"encoding/json"
	"testing"

	"anthology/internal/items"
)

func TestEmptyLayoutKeepsShelfBooksAndUnplacedItems(t *testing.T) {
	ctx := context.Background()
	svc, shelf, itemRepo := newShelfFixture(t, nil)
	owner := shelf.Shelf.OwnerID
	books := []items.Item{
		createTestBook(t, itemRepo, owner, "Placed", ""),
		createTestBook(t, itemRepo, owner, "Unplaced", ""),
	}
	shelfID, slot := shelf.Shelf.ID, shelf.Slots[0]
	if _, err := svc.AssignItem(ctx, shelfID, slot.ID, books[0].ID, owner); err != nil {
		t.Fatal(err)
	}
	seedUnplaced(t, svc, slot, books[1])
	empty, displaced, err := svc.UpdateLayout(ctx, shelfID, owner, UpdateLayoutInput{Slots: []LayoutSlotInput{}})
	if err != nil {
		t.Fatal(err)
	}
	if empty.Shelf.ID != shelfID || len(empty.Rows) != 0 || len(empty.Slots) != 0 || len(empty.Placements) != 0 || len(empty.Unplaced) != 1 || len(displaced) != 1 {
		t.Fatalf("unexpected empty result %+v / %v", empty, displaced)
	}
	book, err := itemRepo.Get(ctx, books[0].ID, owner)
	if err != nil || book.ShelfPlacement != nil {
		t.Fatalf("lost book or stale placement: %+v %v", book, err)
	}
	persisted, err := svc.GetShelf(ctx, shelfID, owner)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(persisted)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]json.RawMessage
	if err = json.Unmarshal(encoded, &result); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"rows", "slots", "placements"} {
		if string(result[field]) != "[]" {
			t.Fatalf("%s must serialize as [], got %s", field, result[field])
		}
	}
	rebuilt, _, err := svc.UpdateLayout(ctx, shelfID, owner, UpdateLayoutInput{Slots: []LayoutSlotInput{{NewSlot: true, XEndNorm: 1, YEndNorm: 1}}})
	if err != nil || len(rebuilt.Slots) != 1 || len(rebuilt.Unplaced) != 1 || len(rebuilt.Placements) != 0 {
		t.Fatalf("failed rebuild: %+v %v", rebuilt, err)
	}
}
