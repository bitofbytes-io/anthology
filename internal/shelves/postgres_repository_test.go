package shelves

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"anthology/internal/catalog"
	"anthology/internal/items"
	"anthology/internal/platform/testdb"

	"github.com/google/uuid"
)

func TestPostgresConcurrentAssignmentsKeepOnePlacement(t *testing.T) {
	db := testdb.Open(t)
	owner, item := testdb.CreateOwner(t, db), uuid.New()
	if _, err := db.Exec(`INSERT INTO items(id,title,item_type,owner_id,created_at,updated_at) VALUES($1,'Book','book',$2,now(),now())`, item, owner); err != nil {
		t.Fatal(err)
	}

	repo := NewPostgresRepository(db)
	service := NewService(repo, nil, nil, nil)
	first := createTestShelf(t, service, owner)
	second, err := service.CreateShelf(t.Context(), CreateShelfInput{Name: "Other", PhotoURL: "https://example.com/shelf.jpg"}, owner)
	if err != nil {
		t.Fatal(err)
	}

	// Keep the first assignment uncommitted until PostgreSQL confirms that
	// the second is waiting on it. A start signal alone can let them run serially.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO item_shelf_locations(id,item_id,shelf_id,shelf_slot_id)
		SELECT $1,id,$2,$3 FROM items WHERE id=$4 FOR UPDATE`, uuid.New(), first.Shelf.ID, first.Slots[0].ID, item); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := repo.AssignItemToSlot(ctx, second.Shelf.ID, owner, second.Slots[0].ID, item, MoveToSlot)
		done <- err
	}()
	for waiting := false; !waiting; {
		select {
		case err := <-done:
			t.Fatalf("second assignment finished before the first committed: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
		if err := tx.GetContext(ctx, &waiting, `SELECT EXISTS (
			SELECT FROM pg_locks WHERE NOT granted AND pg_backend_pid() = ANY(pg_blocking_pids(pid)))`); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	var slots []uuid.UUID
	if err := db.Select(&slots, `SELECT shelf_slot_id FROM item_shelf_locations WHERE item_id=$1`, item); err != nil {
		t.Fatal(err)
	}
	if len(slots) != 1 || slots[0] != second.Slots[0].ID {
		t.Fatalf("got slots %v, want only %s", slots, second.Slots[0].ID)
	}

	// A queued removal must not detach a replacement in the very same slot.
	slot := second.Slots[0]
	var original uuid.UUID
	if err := db.Get(&original, `SELECT id FROM item_shelf_locations WHERE item_id=$1`, item); err != nil {
		t.Fatal(err)
	}
	if err := repo.RemoveItemFromSlot(ctx, slot.ShelfID, owner, slot.ID, item, &original); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.AssignItemToSlot(ctx, slot.ShelfID, owner, slot.ID, item, MoveToSlot); err != nil {
		t.Fatal(err)
	}
	if err := repo.RemoveItemFromSlot(ctx, slot.ShelfID, owner, slot.ID, item, &original); !errors.Is(err, ErrPlacementChanged) {
		t.Fatalf("stale removal: %v, want conflict", err)
	}
	if changed, err := repo.AssignItemToSlot(ctx, slot.ShelfID, owner, slot.ID, item, ConfirmSlot); err != nil || changed {
		t.Fatalf("replacement lost: changed=%t, err=%v", changed, err)
	}
}

// ANTHOLOGY_TEST_DATABASE_URL must name a dedicated, disposable test database.
func TestPostgresLayoutRemovalPreservesSurvivors(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	for _, dimension := range []string{"row", "column"} {
		for removedIndex := 0; removedIndex < 3; removedIndex++ {
			t.Run(fmt.Sprintf("%s%d", dimension, removedIndex), func(t *testing.T) {
				owner := testdb.CreateOwner(t, db)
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
				// The removal positions above exercise the same rollback and
				// rebuild path. Run the expensive follow-up once.
				if dimension != "row" || removedIndex != 1 {
					return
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
	owners := []uuid.UUID{testdb.CreateOwner(t, db), testdb.CreateOwner(t, db)}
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

type simultaneousCatalog struct {
	ready   chan struct{}
	release chan struct{}
}

func (c simultaneousCatalog) Lookup(ctx context.Context, _ string, _ catalog.Category) ([]catalog.Metadata, error) {
	c.ready <- struct{}{}
	select {
	case <-c.release:
		return []catalog.Metadata{
			{Title: "Unverified", ItemType: "book"},
			{Title: "Scanned", ItemType: "book", ISBN13: "9780306406157"},
		}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestConcurrentScansCreateOneBook(t *testing.T) {
	db := testdb.Open(t)
	owner := testdb.CreateOwner(t, db)
	ir := items.NewPostgresRepository(db)
	lookup := simultaneousCatalog{make(chan struct{}, 2), make(chan struct{})}
	svc := NewService(NewPostgresRepository(db), ir, lookup, items.NewService(ir))
	shelf := createTestShelf(t, svc, owner)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	type outcome struct {
		status ScanStatus
		err    error
	}
	results := make(chan outcome, 2)
	for _, isbn := range []string{"9780306406157", "0306406152"} {
		go func() {
			result, err := svc.ScanAndAssign(ctx, shelf.Shelf.ID, shelf.Slots[0].ID, isbn, owner)
			results <- outcome{result.Status, err}
		}()
	}
	for range 2 {
		select {
		case <-lookup.ready:
		case early := <-results:
			t.Fatalf("scan finished before lookup: %+v", early)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	close(lookup.release)
	var created int
	for range 2 {
		got := <-results
		switch {
		case got.err == nil && got.status == ScanStatusCreated:
			created++
		case got.err == nil && got.status == ScanStatusPresent:
		case errors.Is(got.err, ErrPlacementChanged):
			// The other scan found the book between insertion and placement.
		default:
			t.Fatalf("unexpected scan outcome: %+v", got)
		}
	}
	if created != 1 {
		t.Fatalf("got %d created results, want one", created)
	}
	books, err := ir.List(ctx, items.ListOptions{OwnerID: owner})
	if err != nil || len(books) != 1 || books[0].Title != "Scanned" || books[0].ShelfPlacement == nil || books[0].ShelfPlacement.SlotID != shelf.Slots[0].ID {
		t.Fatalf("expected one placed book, got %+v, %v", books, err)
	}
}

func TestDelayedScanPreservesInterveningPlacement(t *testing.T) {
	db := testdb.Open(t)
	for _, action := range []string{"place", "remove", "delete slot"} {
		t.Run(action, func(t *testing.T) {
			owner := testdb.CreateOwner(t, db)
			ir := items.NewPostgresRepository(db)
			lookup := simultaneousCatalog{make(chan struct{}, 1), make(chan struct{})}
			library := items.NewService(ir)
			svc := NewService(NewPostgresRepository(db), ir, lookup, library)
			first := createTestShelf(t, svc, owner)
			second, err := svc.CreateShelf(t.Context(), CreateShelfInput{Name: "Second", PhotoURL: "https://example.com/shelf.jpg"}, owner)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			const isbn = "9780306406157"
			done := make(chan error, 1)
			go func() {
				_, err := svc.ScanAndAssign(ctx, first.Shelf.ID, first.Slots[0].ID, isbn, owner)
				done <- err
			}()
			select {
			case <-lookup.ready:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			book, err := library.Create(ctx, items.CreateItemInput{OwnerID: owner, ItemType: items.ItemTypeBook, Title: "Owned", ISBN13: isbn})
			if err != nil {
				t.Fatal(err)
			}
			slot := second.Slots[0]
			if _, err := svc.AssignItem(ctx, slot.ShelfID, slot.ID, book.ID, owner); err != nil {
				t.Fatal(err)
			}
			wantSlot := uuid.Nil
			switch action {
			case "place":
				wantSlot = slot.ID
				if _, err := svc.PlaceUnshelvedItem(ctx, first.Shelf.ID, first.Slots[0].ID, book.ID, owner); !errors.Is(err, ErrPlacementChanged) {
					t.Fatalf("stale unshelved list: %v, want placement conflict", err)
				}
				if changed, err := svc.repo.AssignItemToSlot(ctx, slot.ShelfID, owner, slot.ID, book.ID, MoveToSlot); err != nil || changed {
					t.Fatalf("same slot should be unchanged: changed=%t, err=%v", changed, err)
				}
			case "remove":
				if _, err := svc.RemoveItem(ctx, slot.ShelfID, slot.ID, book.ID, owner, nil); err != nil {
					t.Fatal(err)
				}
				if _, err := svc.repo.AssignItemToSlot(ctx, first.Shelf.ID, owner, first.Slots[0].ID, book.ID, PlaceIfUnassigned); !errors.Is(err, ErrPlacementChanged) {
					t.Fatalf("delayed placement after removal: %v, want placement conflict", err)
				}
			case "delete slot":
				if _, _, err := svc.UpdateLayout(ctx, slot.ShelfID, owner, UpdateLayoutInput{Slots: []LayoutSlotInput{}}); err != nil {
					t.Fatal(err)
				}
			}
			close(lookup.release)
			if err := <-done; !errors.Is(err, ErrPlacementChanged) {
				t.Fatalf("delayed scan: %v, want placement conflict", err)
			}
			got, err := library.Get(ctx, book.ID, owner)
			if err != nil {
				t.Fatal(err)
			}
			gotSlot := uuid.Nil
			if got.ShelfPlacement != nil {
				gotSlot = got.ShelfPlacement.SlotID
			}
			if gotSlot != wantSlot {
				t.Fatalf("intervening change lost: got slot %v, want %v", gotSlot, wantSlot)
			}
			moved, err := svc.ScanAndAssign(ctx, first.Shelf.ID, first.Slots[0].ID, isbn, owner)
			if err != nil || moved.Status != ScanStatusMoved || moved.Item.ID != book.ID {
				t.Fatalf("deliberate rescan: %+v, %v", moved, err)
			}
		})
	}
}
