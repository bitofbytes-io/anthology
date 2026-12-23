package items

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"anthology/internal/platform/testdb"
)

func TestPostgresRepositoryTargetedLookups(t *testing.T) {
	db := testdb.Open(t)
	assertTargetedLookups(t, NewPostgresRepository(db), testdb.CreateOwner(t, db), testdb.CreateOwner(t, db))
}

// The regression only shows on a database with a linguistic collation (for
// example initdb --locale-provider=icu --icu-locale=en-US, or glibc en_US);
// under a C-like collation the test passes either way.
func TestPostgresRepositoryLetterFiltering(t *testing.T) {
	db := testdb.Open(t)
	assertLetterFiltering(t, NewPostgresRepository(db), testdb.CreateOwner(t, db))
}

func TestPostgresRepositoryOwnerIsolation(t *testing.T) {
	db := testdb.Open(t)
	repo := NewPostgresRepository(db)
	ctx := context.Background()
	alice, bob := testdb.CreateOwner(t, db), testdb.CreateOwner(t, db)
	now := time.Now().UTC().Truncate(time.Second)

	create := func(owner uuid.UUID, title, isbn, series string) Item {
		t.Helper()
		volume, total := 1, 3
		item, err := repo.Create(ctx, Item{
			ID:            uuid.New(),
			OwnerID:       owner,
			Title:         title,
			ItemType:      ItemTypeBook,
			ISBN13:        isbn,
			ReadingStatus: BookStatusNone,
			SeriesName:    series,
			VolumeNumber:  &volume,
			TotalVolumes:  &total,
			CreatedAt:     now,
			UpdatedAt:     now,
		})
		if err != nil {
			t.Fatalf("create %q: %v", title, err)
		}
		return item
	}
	aliceItem := create(alice, "Alice Book", "9782222222222", "Alice Saga")
	bobItem := create(bob, "Bob Secret", "9781111111111", "Bob Saga")

	if _, err := repo.Get(ctx, bobItem.ID, alice); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get across owners = %v; want ErrNotFound", err)
	}

	listed, err := repo.List(ctx, ListOptions{OwnerID: alice})
	if err != nil || len(listed) != 1 || listed[0].ID != aliceItem.ID {
		t.Fatalf("List for alice = %+v, %v; want only her item", listed, err)
	}

	byID, err := repo.ListByIDs(ctx, []uuid.UUID{bobItem.ID}, alice)
	if err != nil || len(byID) != 0 {
		t.Fatalf("ListByIDs across owners = %+v, %v; want none", byID, err)
	}

	if _, err := repo.FindByISBN(ctx, bobItem.ISBN13, alice); !errors.Is(err, ErrNotFound) {
		t.Fatalf("FindByISBN across owners = %v; want ErrNotFound", err)
	}

	duplicates, err := repo.FindDuplicates(ctx, DuplicateCheckInput{Title: bobItem.Title, ISBN13: bobItem.ISBN13}, alice)
	if err != nil || len(duplicates) != 0 {
		t.Fatalf("FindDuplicates across owners = %+v, %v; want none", duplicates, err)
	}

	histogram, err := repo.Histogram(ctx, HistogramOptions{OwnerID: alice})
	if err != nil || histogram["A"] != 1 || histogram["B"] != 0 {
		t.Fatalf("Histogram for alice = %v, %v; want only her item", histogram, err)
	}

	hijack := func(item *Item) error {
		item.Title = "Hijacked"
		return nil
	}
	if _, err := repo.Update(ctx, bobItem.ID, alice, hijack); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update across owners = %v; want ErrNotFound", err)
	}

	if err := repo.Delete(ctx, bobItem.ID, alice); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete across owners = %v; want ErrNotFound", err)
	}

	series, err := repo.ListSeries(ctx, alice, true)
	if err != nil || len(series) != 1 || series[0].SeriesName != "Alice Saga" || len(series[0].Items) != 1 {
		t.Fatalf("ListSeries for alice = %+v, %v; want only her series", series, err)
	}

	if _, err := repo.GetSeriesByName(ctx, "Bob Saga", alice); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetSeriesByName across owners = %v; want ErrNotFound", err)
	}

	if _, err := repo.UpdateSeries(ctx, "Bob Saga", SeriesUpdate{NewName: "Stolen Saga"}, alice); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rename across owners: %v", err)
	}
	if cleared, err := repo.ClearSeriesName(ctx, "Bob Saga", alice); err != nil || cleared != 0 {
		t.Fatalf("ClearSeriesName across owners = %d, %v; want 0 rows", cleared, err)
	}

	stored, err := repo.Get(ctx, bobItem.ID, bob)
	if err != nil {
		t.Fatalf("Get for bob: %v", err)
	}
	if stored.Title != "Bob Secret" || stored.OwnerID != bob || stored.SeriesName != "Bob Saga" ||
		stored.VolumeNumber == nil || *stored.VolumeNumber != 1 || stored.TotalVolumes == nil || *stored.TotalVolumes != 3 {
		t.Fatalf("bob's item was modified by alice's calls: %+v", stored)
	}
	if summary, err := repo.GetSeriesByName(ctx, "Bob Saga", bob); err != nil || summary.OwnedCount != 1 {
		t.Fatalf("GetSeriesByName for bob = %+v, %v; want his series intact", summary, err)
	}
}

// Two edits to different fields of one item must both be kept: the second
// update waits for the first one's row lock, then applies its change on top.
func TestPostgresRepositoryUpdateKeepsConcurrentEdits(t *testing.T) {
	db := testdb.Open(t)
	repo := NewPostgresRepository(db)
	ctx := context.Background()
	owner := testdb.CreateOwner(t, db)
	now := time.Now().UTC()
	item, err := repo.Create(ctx, Item{ID: uuid.New(), OwnerID: owner, Title: "Original", ItemType: ItemTypeBook, ReadingStatus: BookStatusNone, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// Give each update a single connection so its backend PID is known
	// while the original pool observes the lock wait.
	newUpdater := func() (*PostgresRepository, int) {
		t.Helper()
		pool := testdb.Open(t)
		pool.SetMaxOpenConns(1)
		var pid int
		if err := pool.GetContext(ctx, &pid, `SELECT pg_backend_pid()`); err != nil {
			t.Fatal(err)
		}
		return NewPostgresRepository(pool), pid
	}
	firstRepo, firstPID := newUpdater()
	secondRepo, secondPID := newUpdater()

	locked, release := make(chan struct{}), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		_, err := firstRepo.Update(ctx, item.ID, owner, func(item *Item) error {
			close(locked)
			<-release
			item.Title = "Retitled"
			return nil
		})
		first <- err
	}()
	select {
	case <-locked:
	case err := <-first:
		t.Fatalf("first update: %v", err)
	}

	second := make(chan error, 1)
	go func() {
		_, err := secondRepo.Update(ctx, item.ID, owner, func(item *Item) error {
			item.Notes = "Annotated"
			return nil
		})
		second <- err
	}()
	// Release the first update only once PostgreSQL shows the second one
	// waiting on the row lock; otherwise it could read after the first commit
	// and pass without any locking.
	deadline := time.After(10 * time.Second)
	for waiting := false; !waiting; {
		select {
		case err := <-second:
			close(release)
			t.Fatalf("second update finished while the first held the item: %v", err)
		case <-deadline:
			close(release)
			t.Fatal("second update never waited on the item's row lock")
		case <-time.After(10 * time.Millisecond):
		}
		if err := db.GetContext(ctx, &waiting, `SELECT EXISTS (
SELECT 1 FROM pg_stat_activity
WHERE pid = $2 AND $1 = ANY(pg_blocking_pids(pid))
  AND wait_event_type = 'Lock' AND wait_event IN ('transactionid', 'tuple'))`, firstPID, secondPID); err != nil {
			close(release)
			t.Fatalf("check lock wait: %v", err)
		}
	}
	close(release)

	if err := <-first; err != nil {
		t.Fatalf("first update: %v", err)
	}
	if err := <-second; err != nil {
		t.Fatalf("second update: %v", err)
	}
	stored, err := repo.Get(ctx, item.ID, owner)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if stored.Title != "Retitled" || stored.Notes != "Annotated" {
		t.Fatalf("stored title %q, notes %q; want both edits kept", stored.Title, stored.Notes)
	}
}

func TestConcurrentSeriesRenameAndSummary(t *testing.T) {
	first, second := testdb.Open(t), testdb.Open(t)
	owner := testdb.CreateOwner(t, first)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	a, b := NewService(NewPostgresRepository(first)), NewService(NewPostgresRepository(second))
	for _, name := range []string{"First", "Second"} {
		for _, n := range []int{1, 1, 3} {
			_, err := a.Create(ctx, CreateItemInput{OwnerID: owner, Title: name, ItemType: ItemTypeBook, SeriesName: name, VolumeNumber: &n, TotalVolumes: new(4), CoverImage: "data:image/png;base64,YQ=="})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for name, svc := range map[string]*Service{"First": a, "Second": b} {
		go func() {
			<-start
			_, err := svc.UpdateSeries(ctx, name, SeriesUpdate{NewName: "Target"}, owner)
			results <- err
		}()
	}
	close(start)
	one, two := <-results, <-results
	if one != nil {
		one, two = two, one
	}
	if one != nil || !errors.Is(two, ErrValidation) {
		t.Fatalf("expected one winner and one collision: %v %v", one, two)
	}
	if _, err := a.UpdateSeries(ctx, "Missing", SeriesUpdate{NewName: "Target"}, owner); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stale rename: %v", err)
	}
	if _, err := a.UpdateSeries(ctx, "Target", SeriesUpdate{NewName: "TARGET"}, owner); err != nil {
		t.Fatal(err)
	}
	for _, include := range []bool{false, true} {
		result, err := a.ListSeries(ctx, SeriesListOptions{IncludeItems: include}, owner)
		if err != nil || len(result.Series) != 2 {
			t.Fatalf("series: %+v, %v", result, err)
		}
		for _, summary := range result.Series {
			if summary.OwnedCount != 3 || !slices.Equal(summary.MissingVolumes, []int{2, 4}) || include != (len(summary.Items) == 3) {
				t.Fatalf("include %t: %+v", include, summary)
			}
		}
	}
	exported, err := a.List(ctx, ListOptions{OwnerID: owner, ForExport: true})
	if err != nil || len(exported) != 6 || exported[0].CoverImage != "" {
		t.Fatalf("export projection: %v %v", exported, err)
	}
}

func TestUpdateSeriesVolumesIsAtomic(t *testing.T) {
	db := testdb.Open(t)
	owner, other := testdb.CreateOwner(t, db), testdb.CreateOwner(t, db)
	s := NewService(NewPostgresRepository(db))
	ctx := t.Context()
	for _, user := range []uuid.UUID{owner, other} {
		for _, title := range []string{"A", "B"} {
			if _, err := s.Create(ctx, CreateItemInput{OwnerID: user, Title: title, ItemType: ItemTypeBook, SeriesName: "Old", Notes: "keep"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	get := func(name string, user uuid.UUID) SeriesSummary {
		t.Helper()
		v, err := s.GetSeriesByName(ctx, name, user)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	a, b := get("Old", owner).Items[0], get("Old", owner).Items[1]
	foreign := get("Old", other).Items[0]
	first := SeriesVolume{ID: a.ID, VolumeNumber: new(2), UpdatedAt: a.UpdatedAt}
	second := SeriesVolume{ID: b.ID, VolumeNumber: new(1), UpdatedAt: b.UpdatedAt}
	for _, invalid := range [][]SeriesVolume{
		{first}, {first, first}, {first, {ID: foreign.ID, UpdatedAt: foreign.UpdatedAt}},
		{first, {ID: b.ID, UpdatedAt: b.UpdatedAt.Add(-time.Second)}},
	} {
		_, err := s.UpdateSeries(ctx, "Old", SeriesUpdate{NewName: "New", Volumes: &SeriesVolumes{TotalVolumes: new(2), Books: invalid}}, owner)
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("expected rejected edit, got %v", err)
		}
		if orig := get("Old", owner); orig.OwnedCount != 2 || orig.TotalVolumes != nil || orig.Items[0].VolumeNumber != nil {
			t.Fatalf("partial edit: %+v", orig)
		}
	}
	changed, err := s.UpdateSeries(ctx, "Old", SeriesUpdate{NewName: "New", Volumes: &SeriesVolumes{TotalVolumes: new(2), Books: []SeriesVolume{first, second}}}, owner)
	if err != nil || changed.Status != SeriesStatusComplete || changed.Items[0].ID != b.ID || *changed.Items[1].VolumeNumber != 2 || *changed.Items[0].TotalVolumes != 2 || changed.Items[0].Notes != "keep" {
		t.Fatalf("saved: %+v %v", changed, err)
	}
	if get("Old", other).TotalVolumes != nil {
		t.Fatal("updated other owner's series")
	}
	changed, err = s.UpdateSeries(ctx, "New", SeriesUpdate{NewName: "New", Volumes: &SeriesVolumes{Books: []SeriesVolume{
		{ID: b.ID, UpdatedAt: changed.Items[0].UpdatedAt},
		{ID: a.ID, UpdatedAt: changed.Items[1].UpdatedAt, VolumeNumber: new(3)},
	}}}, owner)
	if err != nil || changed.TotalVolumes != nil || changed.Items[1].VolumeNumber != nil || !slices.Equal(changed.MissingVolumes, []int{1, 2}) {
		t.Fatalf("cleared: %+v %v", changed, err)
	}
}

func TestSeriesEditWaitsForPendingAddition(t *testing.T) {
	db, editor := testdb.Open(t), testdb.Open(t)
	owner := testdb.CreateOwner(t, db)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	editor.SetMaxOpenConns(1)
	var pid int
	if err := editor.GetContext(ctx, &pid, `SELECT pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewPostgresRepository(editor))
	a, err := svc.Create(ctx, CreateItemInput{OwnerID: owner, Title: "A", ItemType: ItemTypeBook, SeriesName: "Old"})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO items (id,owner_id,title,item_type,series_name,created_at,updated_at)
	VALUES ($1,$2,'B','book','Old',NOW(),NOW())`, uuid.New(), owner); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		_, err := svc.UpdateSeries(ctx, "Old", SeriesUpdate{NewName: "New", Volumes: &SeriesVolumes{
			TotalVolumes: new(2), Books: []SeriesVolume{{ID: a.ID, UpdatedAt: a.UpdatedAt, VolumeNumber: new(1)}},
		}}, owner)
		result <- err
	}()
	// Commit only once the series edit actually waits on the pending insert.
	for waiting := false; !waiting; {
		select {
		case err := <-result:
			t.Fatalf("edit bypassed pending addition: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
		if err := tx.GetContext(ctx, &waiting, `SELECT pg_backend_pid() = ANY(pg_blocking_pids($1))`, pid); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, ErrValidation) {
		t.Fatalf("expected stale edit, got %v", err)
	}
	if original, err := svc.GetSeriesByName(ctx, "Old", owner); err != nil || original.OwnedCount != 2 || original.TotalVolumes != nil {
		t.Fatalf("expected both original books without a total: %+v %v", original, err)
	}
}

func TestRenumberPreservesIndividualTotals(t *testing.T) {
	db := testdb.Open(t)
	owner := testdb.CreateOwner(t, db)
	s := NewService(NewPostgresRepository(db))
	ctx := t.Context()
	volumes := &SeriesVolumes{PreserveTotals: true}
	for i, total := range []*int{nil, new(3), new(5)} {
		item, err := s.Create(ctx, CreateItemInput{OwnerID: owner, Title: "Book", ItemType: ItemTypeBook, SeriesName: "Set", TotalVolumes: total})
		if err != nil {
			t.Fatal(err)
		}
		volumes.Books = append(volumes.Books, SeriesVolume{ID: item.ID, UpdatedAt: item.UpdatedAt, VolumeNumber: new(i + 1)})
	}
	got, err := s.UpdateSeries(ctx, "Set", SeriesUpdate{NewName: "Set", Volumes: volumes}, owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 3 || got.Items[0].TotalVolumes != nil || *got.Items[1].TotalVolumes != 3 || *got.Items[2].TotalVolumes != 5 {
		t.Fatalf("changed individual totals: %+v", got)
	}
}
