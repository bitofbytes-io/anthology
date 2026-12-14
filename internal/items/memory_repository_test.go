package items

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestInMemoryRepositoryUpdateRequiresOwner(t *testing.T) {
	repo := NewInMemoryRepository(nil)
	ctx := context.Background()

	item := Item{
		ID:       uuid.New(),
		OwnerID:  testOwnerID,
		Title:    "Original",
		ItemType: ItemTypeBook,
	}

	if _, err := repo.Create(ctx, item); err != nil {
		t.Fatalf("expected item to be created: %v", err)
	}

	changeTitle := func(item *Item) error {
		item.Title = "Changed"
		return nil
	}

	if _, err := repo.Update(ctx, item.ID, uuid.New(), changeTitle); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for owner mismatch, got %v", err)
	}

	got, err := repo.Get(ctx, item.ID, item.OwnerID)
	if err != nil {
		t.Fatalf("expected item to be retrievable: %v", err)
	}
	if got.Title != "Original" {
		t.Fatalf("expected original title to remain, got %q", got.Title)
	}
}

func TestInMemoryRepositoryFailedUpdateLeavesPointerFieldsUnchanged(t *testing.T) {
	repo := NewInMemoryRepository(nil)
	ctx := context.Background()

	rating := 3
	price := 12.5
	item := Item{
		ID:             uuid.New(),
		OwnerID:        testOwnerID,
		Title:          "Original",
		ItemType:       ItemTypeBook,
		Rating:         &rating,
		RetailPriceUsd: &price,
		ShelfPlacement: &ShelfPlacement{ShelfName: "Hall", RowIndex: 1},
	}
	if _, err := repo.Create(ctx, item); err != nil {
		t.Fatalf("expected item to be created: %v", err)
	}

	errAbort := errors.New("abort")
	_, err := repo.Update(ctx, item.ID, item.OwnerID, func(item *Item) error {
		*item.Rating = 5
		*item.RetailPriceUsd = 99
		item.ShelfPlacement.RowIndex = 7
		item.Title = "Changed"
		return errAbort
	})
	if !errors.Is(err, errAbort) {
		t.Fatalf("expected apply error to be returned, got %v", err)
	}

	got, err := repo.Get(ctx, item.ID, item.OwnerID)
	if err != nil {
		t.Fatalf("expected item to be retrievable: %v", err)
	}
	if got.Title != "Original" {
		t.Fatalf("expected original title to remain, got %q", got.Title)
	}
	if got.Rating == nil || *got.Rating != 3 {
		t.Fatalf("expected rating 3 to remain, got %v", got.Rating)
	}
	if got.RetailPriceUsd == nil || *got.RetailPriceUsd != 12.5 {
		t.Fatalf("expected price 12.5 to remain, got %v", got.RetailPriceUsd)
	}
	if got.ShelfPlacement == nil || got.ShelfPlacement.RowIndex != 1 {
		t.Fatalf("expected shelf row 1 to remain, got %+v", got.ShelfPlacement)
	}
}
