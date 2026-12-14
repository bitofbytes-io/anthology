package items

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

// testOwnerID is a fixed UUID for tests
var testOwnerID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

func TestServiceCreateSetsIDAndTimestamps(t *testing.T) {
	svc := NewService(NewInMemoryRepository(nil))
	item, err := svc.Create(t.Context(), CreateItemInput{OwnerID: testOwnerID, Title: "Dune", ItemType: ItemTypeBook})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if item.ID == uuid.Nil || item.CreatedAt.IsZero() || item.UpdatedAt.IsZero() {
		t.Fatalf("missing ID or timestamps: id=%v created=%v updated=%v", item.ID, item.CreatedAt, item.UpdatedAt)
	}
}

func TestServicePreservesProvidedTimestampsUntilUpdate(t *testing.T) {
	svc := NewService(NewInMemoryRepository(nil))
	createdAt := time.Date(2024, 2, 1, 12, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2024, 2, 2, 15, 30, 0, 0, time.UTC)

	item, err := svc.Create(t.Context(), CreateItemInput{
		OwnerID:   testOwnerID,
		Title:     "Timestamped",
		ItemType:  ItemTypeBook,
		CreatedAt: &createdAt,
		UpdatedAt: &updatedAt,
	})
	if err != nil {
		t.Fatalf("expected item to be created: %v", err)
	}

	if !item.CreatedAt.Equal(createdAt) {
		t.Fatalf("expected createdAt to be %s", createdAt.Format(time.RFC3339))
	}
	if !item.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("expected updatedAt to be %s", updatedAt.Format(time.RFC3339))
	}

	updated, err := svc.Update(t.Context(), item.ID, testOwnerID, patchOf(t, map[string]any{"title": "Updated"}))
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if !updated.CreatedAt.Equal(createdAt) || !updated.UpdatedAt.After(updatedAt) {
		t.Fatalf("unexpected timestamps after update: created=%v updated=%v", updated.CreatedAt, updated.UpdatedAt)
	}
}

// patchOf builds an update patch from fields, as the API would parse the
// equivalent JSON body. A nil value sends an explicit null.
func patchOf(t *testing.T, fields map[string]any) ItemPatch {
	t.Helper()
	body, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("marshal patch: %v", err)
	}
	patch, err := ParseItemPatch(body)
	if err != nil {
		t.Fatalf("parse patch %s: %v", body, err)
	}
	return patch
}
