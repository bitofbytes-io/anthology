package shelves

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"anthology/internal/items"
	"anthology/internal/platform/testdb"

	"github.com/google/uuid"
)

func TestPostgresConcurrentAssignmentsKeepOnePlacement(t *testing.T) {
	db := testdb.Open(t)
	owner, item := uuid.New(), uuid.New()
	if _, err := db.Exec(`INSERT INTO users(id,email,oauth_provider,oauth_provider_id) VALUES($1,$2,'test',$2)`, owner, owner.String()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM items WHERE owner_id=$1`, owner)
		_, _ = db.Exec(`DELETE FROM users WHERE id=$1`, owner)
	})
	if _, err := db.Exec(`INSERT INTO items(id,title,item_type,owner_id,created_at,updated_at) VALUES($1,'Book','book',$2,now(),now())`, item, owner); err != nil {
		t.Fatal(err)
	}

	// Give each assignment an established connection before racing the two writes.
	repos := []Repository{NewPostgresRepository(db), NewPostgresRepository(testdb.Open(t))}
	slots := make([]ShelfSlot, len(repos))
	for i, repo := range repos {
		service := NewService(repo, nil, nil, nil)
		shelf, err := service.CreateShelf(t.Context(), CreateShelfInput{
			Name:     fmt.Sprintf("Shelf %d", i),
			PhotoURL: "https://example.com/shelf.jpg",
		}, owner)
		if err != nil {
			t.Fatal(err)
		}
		slots[i] = shelf.Slots[0]
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, slot := range slots {
		wg.Go(func() {
			<-start
			if _, err := repos[i].AssignItemToSlot(t.Context(), slot.ShelfID, owner, slot.ID, item); err != nil {
				t.Error(err)
			}
		})
	}
	close(start)
	wg.Wait()

	var count int
	if err := db.Get(&count, `SELECT count(*) FROM item_shelf_locations WHERE item_id=$1`, item); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("got %d placements for one item, want 1", count)
	}
}

// ANTHOLOGY_TEST_DATABASE_URL must name a dedicated, disposable test database.
func TestPostgresLayoutRemovalPreservesSurvivors(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	for _, dimension := range []string{"row", "column"} {
		for removedIndex := 0; removedIndex < 3; removedIndex++ {
			t.Run(fmt.Sprintf("%s%d", dimension, removedIndex), func(t *testing.T) {
				owner := uuid.New()
				if _, err := db.Exec(`INSERT INTO users(id,email,oauth_provider,oauth_provider_id) VALUES($1,$2,'test',$2)`, owner, owner.String()); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id=$1`, owner) })
				now := time.Now().UTC()
				books := make([]items.Item, 4)
				for i := range books {
					books[i] = items.Item{ID: uuid.New(), OwnerID: owner, Title: fmt.Sprintf("Book %d", i), ItemType: items.ItemTypeBook, CreatedAt: now, UpdatedAt: now}
					if _, err := db.Exec(`INSERT INTO items(id,title,item_type,owner_id,created_at,updated_at) VALUES($1,$2,'book',$3,$4,$4)`, books[i].ID, books[i].Title, owner, now); err != nil {
						t.Fatal(err)
					}
				}
				// Use the in-memory item repository to exercise the placement cache.
				itemRepo := items.NewInMemoryRepository(books)
				repo := NewPostgresRepository(db)
				service := NewService(repo, itemRepo, nil, items.NewService(itemRepo))
				shelfID := createTestShelf(t, service, owner).Shelf.ID
				inputs := make([]LayoutSlotInput, 3)
				for i := range inputs {
					inputs[i] = LayoutSlotInput{XEndNorm: 1, YEndNorm: 1}
					if dimension == "row" {
						inputs[i].RowIndex = i
					} else {
						inputs[i].ColIndex = i
					}
				}
				before, _, err := service.UpdateLayout(ctx, shelfID, owner, UpdateLayoutInput{Slots: inputs})
				if err != nil {
					t.Fatal(err)
				}
				for i, slot := range before.Slots {
					if _, err := service.AssignItem(ctx, shelfID, slot.ID, books[i].ID, owner); err != nil {
						t.Fatal(err)
					}
				}
				seedUnplaced(t, service, before.Slots[0], books[3])

				var next []LayoutSlotInput
				for i, slot := range before.Slots {
					if i == removedIndex {
						continue
					}
					input := inputs[len(next)]
					input.SlotID = &slot.ID
					next = append(next, input)
				}
				after, displaced, err := service.UpdateLayout(ctx, shelfID, owner, UpdateLayoutInput{Slots: next})
				if err != nil {
					t.Fatal(err)
				}
				if len(after.Slots) != 2 || len(after.Placements) != 2 || len(after.Unplaced) != 1 || len(displaced) != 1 {
					t.Fatalf("unexpected layout: %+v displaced=%v", after, displaced)
				}
				for i, slot := range after.Slots {
					if slot.ID != *next[i].SlotID {
						t.Fatalf("surviving slot %d changed identity", i)
					}
				}
				slotByBook := make(map[uuid.UUID]*uuid.UUID, len(after.Placements))
				for _, p := range after.Placements {
					if p.Item.ID == books[removedIndex].ID {
						t.Fatal("removed book still placed")
					}
					slotByBook[p.Item.ID] = p.Placement.ShelfSlotID
				}
				for i, slot := range before.Slots {
					if i == removedIndex {
						continue
					}
					if got := slotByBook[books[i].ID]; got == nil || *got != slot.ID {
						t.Fatalf("book %d: got slot %v, want original slot %s", i, got, slot.ID)
					}
				}
				book, err := itemRepo.Get(ctx, books[removedIndex].ID, owner)
				if err != nil || book.ShelfPlacement != nil {
					t.Fatalf("stale cache: %+v %v", book, err)
				}
				var count int
				if err = db.Get(&count, `SELECT count(*) FROM items WHERE owner_id=$1`, owner); err != nil || count != 4 {
					t.Fatalf("catalog changed: %d %v", count, err)
				}
				if err = db.Get(&count, `SELECT count(*) FROM item_shelf_locations WHERE item_id=$1`, books[removedIndex].ID); err != nil || count != 0 {
					t.Fatalf("placement was not deleted: %d %v", count, err)
				}
				// A later SQL error must roll back earlier placement deletion.
				badSlots := append([]ShelfSlot(nil), after.Slots...)
				badSlots[0].ShelfRowID = uuid.New()
				afterRows, afterCols := []ShelfRow{}, []ShelfColumn{}
				for _, r := range after.Rows {
					afterRows = append(afterRows, r.ShelfRow)
					afterCols = append(afterCols, r.Columns...)
				}
				if err = repo.SaveLayout(ctx, shelfID, owner, afterRows, afterCols, badSlots, []uuid.UUID{after.Slots[1].ID}); err == nil {
					t.Fatal("expected foreign key error")
				}
				restored, err := service.GetShelf(ctx, shelfID, owner)
				if err != nil || len(restored.Placements) != 2 || len(restored.Unplaced) != 1 {
					t.Fatalf("rollback lost placements: %+v %v", restored, err)
				}
				// Remove every remaining slot, including the final row/column.
				empty, detached, err := service.UpdateLayout(ctx, shelfID, owner, UpdateLayoutInput{Slots: []LayoutSlotInput{}})
				if err != nil {
					t.Fatal(err)
				}
				if len(empty.Slots) != 0 || len(empty.Rows) != 0 || len(empty.Placements) != 0 || len(empty.Unplaced) != 1 || len(detached) != 2 {
					t.Fatalf("unexpected empty layout: %+v, detached=%v", empty, detached)
				}
				if err = db.Get(&count, `SELECT count(*) FROM items WHERE owner_id=$1`, owner); err != nil || count != 4 {
					t.Fatalf("catalog changed after clear: %d %v", count, err)
				}
				for _, book := range books[:3] {
					cached, err := itemRepo.Get(ctx, book.ID, owner)
					if err != nil || cached.ShelfPlacement != nil {
						t.Fatalf("stale empty-layout cache: %+v %v", cached, err)
					}
				}
				rebuilt, _, err := service.UpdateLayout(ctx, shelfID, owner, UpdateLayoutInput{Slots: []LayoutSlotInput{{NewSlot: true, XEndNorm: 1, YEndNorm: 1}}})
				if err != nil || len(rebuilt.Slots) != 1 || len(rebuilt.Placements) != 0 || len(rebuilt.Unplaced) != 1 {
					t.Fatalf("cannot rebuild cleared shelf: %+v %v", rebuilt, err)
				}
			})
		}
	}
}

// ANTHOLOGY_TEST_DATABASE_URL must name a dedicated, disposable test database.
func TestPostgresCreateShelfDuplicateName(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	repo := NewPostgresRepository(db)
	owners := []uuid.UUID{uuid.New(), uuid.New()}
	for _, owner := range owners {
		if _, err := db.Exec(`INSERT INTO users(id,email,oauth_provider,oauth_provider_id) VALUES($1,$2,'test',$2)`, owner, owner.String()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id=$1`, owner) })
	}
	service := NewService(repo, nil, nil, nil)
	create := func(owner uuid.UUID) error {
		_, err := service.CreateShelf(ctx, CreateShelfInput{Name: "Living room", PhotoURL: "https://example.com/shelf.jpg"}, owner)
		return err
	}

	if err := create(owners[0]); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if err := create(owners[0]); !errors.Is(err, ErrDuplicateName) {
		t.Fatalf("duplicate create: got %v, want ErrDuplicateName", err)
	}
	if err := create(owners[1]); err != nil {
		t.Fatalf("same name for another owner should be allowed: %v", err)
	}
}
