package items

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
)

func newTestItem(owner uuid.UUID, title string) Item {
	now := time.Now().UTC().Truncate(time.Second)
	return Item{ID: uuid.New(), OwnerID: owner, Title: title, ItemType: ItemTypeBook, ISBN13: "9780441172719", ReadingStatus: BookStatusNone, Format: FormatUnknown, CreatedAt: now, UpdatedAt: now}
}

func TestInMemoryInsertSessionExclusion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := NewInMemoryRepository(nil)
		owner := uuid.New()
		ctx := t.Context()
		held, err := repo.BeginExclusiveInserts(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		defer held.Close()
		done := make(chan error, 2)
		go func() {
			waiting, err := repo.BeginExclusiveInserts(ctx, owner)
			if err == nil {
				defer waiting.Close()
				var list []Item
				list, err = waiting.List(ctx)
				if err == nil && !slices.ContainsFunc(list, func(v Item) bool { return v.Title == "Held" }) {
					t.Error("waiting batch did not see held insert")
				}
			}
			done <- err
		}()
		go func() { _, err := repo.Create(ctx, newTestItem(owner, "Manual")); done <- err }()
		synctest.Wait()
		if len(done) != 0 {
			t.Fatal("same-owner write did not wait")
		}
		if _, err := repo.Create(ctx, newTestItem(uuid.New(), "Other owner")); err != nil {
			t.Fatal(err)
		}
		if _, err := held.Insert(ctx, newTestItem(owner, "Held")); err != nil {
			t.Fatal(err)
		}
		held.Close()
		for range 2 {
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		}
	})
}

func TestInMemoryInsertSessionWaitHonoursContext(t *testing.T) {
	repo := NewInMemoryRepository(nil)
	owner := uuid.New()
	session, err := repo.BeginExclusiveInserts(context.Background(), owner)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := repo.BeginExclusiveInserts(ctx, owner); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiting session = %v; want deadline exceeded", err)
	}
	if _, err := repo.Create(ctx, newTestItem(owner, "Manual add")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiting create = %v; want deadline exceeded", err)
	}
	if _, err := session.Insert(context.Background(), newTestItem(uuid.New(), "Wrong owner")); !errors.Is(err, ErrValidation) {
		t.Fatalf("insert for another owner = %v; want validation error", err)
	}
}

func TestBeginImportBatchRequiresExclusiveInserts(t *testing.T) {
	svc := NewService(struct{ Repository }{NewInMemoryRepository(nil)})
	if _, err := svc.BeginImportBatch(context.Background(), uuid.New()); !errors.Is(err, ErrExclusiveInsertsUnsupported) {
		t.Fatalf("BeginImportBatch = %v; want ErrExclusiveInsertsUnsupported", err)
	}
}

func TestImportBatchCreateValidatesAndForcesOwner(t *testing.T) {
	repo := NewInMemoryRepository(nil)
	svc := NewService(repo)
	owner := uuid.New()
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
