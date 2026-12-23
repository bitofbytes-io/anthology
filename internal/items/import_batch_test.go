package items

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newTestItem(owner uuid.UUID, title string) Item {
	now := time.Now().UTC().Truncate(time.Second)
	return Item{ID: uuid.New(), OwnerID: owner, Title: title, ItemType: ItemTypeBook, ISBN13: "9780441172719", ReadingStatus: BookStatusNone, Format: FormatUnknown, CreatedAt: now, UpdatedAt: now}
}

func TestBeginImportBatchRequiresExclusiveInserts(t *testing.T) {
	svc := NewService(struct{ Repository }{})
	if _, err := svc.BeginImportBatch(context.Background(), uuid.New()); !errors.Is(err, ErrExclusiveInsertsUnsupported) {
		t.Fatalf("BeginImportBatch = %v; want ErrExclusiveInsertsUnsupported", err)
	}
}

func TestImportBatchCreateValidatesAndForcesOwner(t *testing.T) {
	repo, owner := newTestRepository(t)
	svc := NewService(repo)
	batch, err := svc.BeginImportBatch(context.Background(), owner)
	if err != nil {
		t.Fatal(err)
	}
	defer batch.Close()
	if _, err := batch.Create(context.Background(), CreateItemInput{ItemType: ItemTypeBook}); !errors.Is(err, ErrValidation) {
		t.Fatalf("invalid item = %v; want validation error", err)
	}
	item, err := batch.Create(context.Background(), CreateItemInput{OwnerID: uuid.New(), Title: " Spaced ", ItemType: ItemTypeBook})
	if err != nil {
		t.Fatal(err)
	}
	if item.OwnerID != owner || item.Title != "Spaced" || item.CreatedAt.IsZero() {
		t.Fatalf("unexpected item %+v", item)
	}
}

func TestNonFinitePriceFailsValidation(t *testing.T) {
	for _, price := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		_, err := NormalizeCreateInput(CreateItemInput{Title: "T", ItemType: ItemTypeBook, RetailPriceUsd: &price})
		if !errors.Is(err, ErrValidation) || err.Error() != "retailPriceUsd must be a finite number" {
			t.Fatalf("price %v: got %v", price, err)
		}
	}
}
