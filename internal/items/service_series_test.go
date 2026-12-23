package items

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestSeriesNameLengthCountsTrimmedCodePoints(t *testing.T) {
	repo, owner := newTestRepository(t)
	service := NewService(repo)
	name := strings.Repeat("📚", 200)
	input := CreateItemInput{OwnerID: owner, ItemType: ItemTypeBook, Title: "One", SeriesName: "  " + name}
	book, err := service.Create(t.Context(), input)
	if err != nil || book.SeriesName != name {
		t.Fatalf("create at limit: %v", err)
	}
	input.SeriesName = name + "a"
	if _, err := service.Create(t.Context(), input); !errors.Is(err, ErrValidation) {
		t.Fatalf("create beyond limit: %v", err)
	}
	if _, err := service.UpdateSeries(t.Context(), name, SeriesUpdate{NewName: name + "a"}, owner); !errors.Is(err, ErrValidation) {
		t.Fatalf("rename beyond limit: %v", err)
	}
	renamed := strings.Repeat("🌍", 200)
	if summary, err := service.UpdateSeries(t.Context(), name, SeriesUpdate{NewName: renamed + "  "}, owner); err != nil || summary.SeriesName != renamed {
		t.Fatalf("rename at limit: %v", err)
	}
}

func TestServiceUpdateSeriesNameReturnsUnexpectedLookupError(t *testing.T) {
	ctx := context.Background()
	lookupErr := errors.New("lookup failed")
	base, owner := newTestRepository(t)
	repo := &seriesUpdateRepo{Repository: base, lookupErr: lookupErr}
	svc := NewService(repo)
	book, err := svc.Create(ctx, CreateItemInput{OwnerID: owner, Title: "Book", ItemType: ItemTypeBook, SeriesName: "Old Series"})
	if err != nil {
		t.Fatal(err)
	}

	_, err = svc.UpdateSeries(ctx, book.SeriesName, SeriesUpdate{NewName: "New Series"}, owner)
	if !errors.Is(err, lookupErr) {
		t.Fatalf("expected lookup error to propagate, got %v", err)
	}

	stored, err := repo.Get(ctx, book.ID, owner)
	if err != nil {
		t.Fatalf("get book after lookup error: %v", err)
	}
	if stored.SeriesName != book.SeriesName {
		t.Fatalf("expected series name to remain %q after lookup error, got %q", book.SeriesName, stored.SeriesName)
	}
}

func TestServiceUpdateSeriesNameRejectsCaseInsensitiveCollision(t *testing.T) {
	repo, owner := newTestRepository(t)
	svc := NewService(repo)
	ctx := context.Background()

	_, err := svc.Create(ctx, CreateItemInput{
		OwnerID:    owner,
		Title:      "First Book",
		ItemType:   ItemTypeBook,
		SeriesName: "abc",
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	_, err = svc.Create(ctx, CreateItemInput{
		OwnerID:    owner,
		Title:      "Second Book",
		ItemType:   ItemTypeBook,
		SeriesName: "ABC",
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	_, err = svc.UpdateSeries(ctx, "abc", SeriesUpdate{NewName: "Abc"}, owner)
	if err == nil || !errors.Is(err, ErrValidation) {
		t.Fatalf("expected validation error for case-insensitive collision, got %v", err)
	}
}

func TestServiceEnrichSeriesSummarySetsMissingCountWhenCompleteWithoutVolumeNumbers(t *testing.T) {
	svc := NewService(nil)

	summary := SeriesSummary{
		SeriesName:   "Saga",
		OwnedCount:   3,
		TotalVolumes: new(3),
		Items: []Item{
			{ItemType: ItemTypeBook, SeriesName: "Saga"},
			{ItemType: ItemTypeBook, SeriesName: "Saga"},
			{ItemType: ItemTypeBook, SeriesName: "Saga"},
		},
	}

	enriched := svc.enrichSeriesSummary(summary)

	if enriched.MissingCount == nil || *enriched.MissingCount != 0 {
		t.Fatalf("expected missingCount to be 0, got %#v", enriched.MissingCount)
	}
	if enriched.Status != SeriesStatusComplete {
		t.Fatalf("expected status to be complete, got %q", enriched.Status)
	}
}

func TestServiceEnrichSeriesSummaryMarksIncompleteWhenTotalsExceedOwnedWithoutVolumeNumbers(t *testing.T) {
	svc := NewService(nil)

	summary := SeriesSummary{
		SeriesName:   "Saga",
		OwnedCount:   2,
		TotalVolumes: new(4),
		Items: []Item{
			{ItemType: ItemTypeBook, SeriesName: "Saga"},
			{ItemType: ItemTypeBook, SeriesName: "Saga"},
		},
	}

	enriched := svc.enrichSeriesSummary(summary)

	if enriched.MissingCount == nil || *enriched.MissingCount != 2 {
		t.Fatalf("expected missingCount to be 2, got %#v", enriched.MissingCount)
	}
	if enriched.Status != SeriesStatusIncomplete {
		t.Fatalf("expected status to be incomplete, got %q", enriched.Status)
	}
}

type seriesUpdateRepo struct {
	Repository
	lookupErr error
}

func (r *seriesUpdateRepo) UpdateSeries(context.Context, string, SeriesUpdate, uuid.UUID) (SeriesSummary, error) {
	return SeriesSummary{}, r.lookupErr
}
