package importer

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"anthology/internal/exporter"
	"anthology/internal/items"
	"anthology/internal/platform/testdb"
)

func TestCSVExportImportRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t)
	sourceOwner := testdb.CreateOwner(t, db)
	service := items.NewService(items.NewPostgresRepository(db))

	at := func(day int) *time.Time {
		v := time.Date(2024, time.March, day, 10, 30, 0, 0, time.UTC)
		return &v
	}

	inputs := []items.CreateItemInput{
		{
			Title:          "=SUM(A1:A2)",
			Creator:        "@author",
			ItemType:       items.ItemTypeBook,
			ReleaseYear:    new(2001),
			PageCount:      new(320),
			CurrentPage:    new(42),
			ISBN13:         "9780000000001",
			ISBN10:         "0000000001",
			Description:    "Line one\nLine two, with comma and \"quotes\"",
			CoverImage:     "https://example.com/cover.jpg",
			Format:         items.FormatHardcover,
			Genre:          items.GenreFiction,
			Rating:         new(8),
			RetailPriceUsd: new(19.99),
			GoogleVolumeId: "vol-123",
			ReadingStatus:  items.BookStatusReading,
			Notes:          "-starts with a dash",
			SeriesName:     "+Plus Series",
			VolumeNumber:   new(2),
			TotalVolumes:   new(5),
			CreatedAt:      at(1),
			UpdatedAt:      at(2),
		},
		{
			Title:         "Finished Book",
			Creator:       "'=already quoted",
			ItemType:      items.ItemTypeBook,
			ReadingStatus: items.BookStatusRead,
			ReadAt:        at(3),
			Notes:         "'plain apostrophe",
			SeriesName:    "Plain Series",
			VolumeNumber:  new(1),
			CreatedAt:     at(3),
			UpdatedAt:     at(4),
		},
		{
			Title:       "Inline Cover Game",
			ItemType:    items.ItemTypeGame,
			CoverImage:  "data:image/png;base64,iVBORw0KGgo=",
			Platform:    "+Switch",
			AgeGroup:    "12+",
			PlayerCount: "1-4",
			CreatedAt:   at(5),
			UpdatedAt:   at(5),
		},
		{
			Title:     "A Movie",
			Creator:   "Director",
			ItemType:  items.ItemTypeMovie,
			CreatedAt: at(6),
			UpdatedAt: at(6),
		},
	}
	for _, input := range inputs {
		input.OwnerID = sourceOwner
		if _, err := service.Create(ctx, input); err != nil {
			t.Fatalf("seed %q: %v", input.Title, err)
		}
	}
	exported, err := service.List(ctx, items.ListOptions{OwnerID: sourceOwner})
	if err != nil {
		t.Fatalf("list source items: %v", err)
	}

	// A legacy library can contain names longer than the current entry limit.
	for i := range exported {
		if exported[i].Title == "Finished Book" {
			exported[i].SeriesName = strings.Repeat("📚", 201)
			// Legacy exports could round a fractional timestamp down to zero.
			// Both the explicit zero and subsecond precision must survive.
			exported[i].CreatedAt = time.Time{}
			exported[i].UpdatedAt = time.Time{}.Add(time.Millisecond)
		}
	}

	var buf bytes.Buffer
	if err := exporter.NewCSVExporter().Export(&buf, exported); err != nil {
		t.Fatalf("export: %v", err)
	}

	csvBytes := buf.Bytes()
	legacy := bytes.Replace(csvBytes, []byte("0001-01-01T00:00:00Z,0001-01-01T00:00:00.001Z"), []byte(","), 1)
	if bytes.Equal(legacy, csvBytes) {
		t.Fatal("missing legacy timestamp fixture")
	}

	for _, file := range []struct {
		name       string
		data       []byte
		blankTimes bool
	}{
		{"current", csvBytes, false},
		{"legacy blank timestamps", legacy, true},
	} {
		t.Run(file.name+"/import", func(t *testing.T) {
			targetOwner := testdb.CreateOwner(t, db)
			summary, err := NewCSVImporter(service, nil).Import(ctx, bytes.NewReader(file.data), targetOwner)
			if err != nil || summary.Imported != len(inputs) || len(summary.Failed) != 0 || len(summary.SkippedDuplicates) != 0 {
				t.Fatalf("import summary: %+v, %v", summary, err)
			}
			assertRoundTrip(t, service, targetOwner, exported, file.blankTimes)
		})

		t.Run(file.name+"/preview and commit", func(t *testing.T) {
			targetOwner := testdb.CreateOwner(t, db)
			importer := NewCSVImporter(service, nil)
			preview, err := importer.Preview(ctx, bytes.NewReader(file.data), targetOwner)
			if err != nil || preview.Ready != len(inputs) {
				t.Fatalf("preview: %+v, %v", preview, err)
			}
			result, err := importer.Commit(ctx, reviewedRows(t, preview, nil), targetOwner)
			if err != nil || result.Added != len(inputs) {
				t.Fatalf("commit: %+v, %v", result, err)
			}
			assertRoundTrip(t, service, targetOwner, exported, file.blankTimes)
		})
	}
}

func assertRoundTrip(t *testing.T, target *items.Service, targetOwner uuid.UUID, exported []items.Item, blankTimes bool) {
	t.Helper()
	imported, err := target.List(context.Background(), items.ListOptions{OwnerID: targetOwner})
	if err != nil {
		t.Fatalf("list imported items: %v", err)
	}
	byTitle := make(map[string]items.Item, len(imported))
	for _, item := range imported {
		byTitle[item.Title] = item
	}

	for _, want := range exported {
		got, ok := byTitle[want.Title]
		if !ok {
			t.Fatalf("item %q missing after round trip", want.Title)
		}
		// Identity differs by design, and inline data: URI covers are omitted
		// from exports to keep files importable.
		want.ID, got.ID = uuid.Nil, uuid.Nil
		want.OwnerID, got.OwnerID = uuid.Nil, uuid.Nil
		if want.Title == "Inline Cover Game" {
			if got.CoverImage != "" {
				t.Fatalf("expected data URI cover to be omitted, got %q", got.CoverImage)
			}
			want.CoverImage = ""
		}
		if blankTimes && want.Title == "Finished Book" {
			if got.CreatedAt.IsZero() || !got.UpdatedAt.Equal(got.CreatedAt) {
				t.Fatalf("missing timestamps should default to creation time: %+v", got)
			}
			want.CreatedAt, want.UpdatedAt = got.CreatedAt, got.UpdatedAt
		}
		// PostgreSQL returns timestamps in the session time zone.
		want.CreatedAt, got.CreatedAt = want.CreatedAt.UTC(), got.CreatedAt.UTC()
		want.UpdatedAt, got.UpdatedAt = want.UpdatedAt.UTC(), got.UpdatedAt.UTC()
		if !reflect.DeepEqual(want, got) {
			t.Fatalf("round trip mismatch for %q:\nwant %+v\ngot  %+v", want.Title, want, got)
		}
	}
}
