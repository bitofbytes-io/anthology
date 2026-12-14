package items

import (
	"maps"
	"slices"
	"testing"
	"time"
)

func TestServiceListAndHistogram(t *testing.T) {
	svc := NewService(NewInMemoryRepository(nil))
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, input := range []CreateItemInput{
		{Title: "Alpha", ItemType: ItemTypeBook},
		{Title: "Children of Dune", ItemType: ItemTypeBook, ReadingStatus: BookStatusReading},
		{Title: "Dune", ItemType: ItemTypeBook, ReadingStatus: BookStatusRead, ReadAt: &start},
		{Title: "Heat", ItemType: ItemTypeMovie},
		{Title: "2048", ItemType: ItemTypeGame},
		{Title: "99 Luftballons", ItemType: ItemTypeMusic},
		{Title: "Blue", ItemType: ItemTypeMusic},
	} {
		input.OwnerID = testOwnerID
		input.CreatedAt = new(start.Add(time.Duration(i) * time.Hour))
		if _, err := svc.Create(t.Context(), input); err != nil {
			t.Fatalf("seed %q: %v", input.Title, err)
		}
	}

	for _, tc := range []struct {
		name string
		opts ListOptions
		want []string
	}{
		{"newest first", ListOptions{}, []string{"Blue", "99 Luftballons", "2048", "Heat", "Dune", "Children of Dune", "Alpha"}},
		{"initial", ListOptions{Initial: new("A")}, []string{"Alpha"}},
		{"non-letter music", ListOptions{ItemType: new(ItemTypeMusic), Initial: new("#")}, []string{"99 Luftballons"}},
		{"newest search match", ListOptions{Query: new("dune"), Limit: new(1)}, []string{"Dune"}},
		{"read", ListOptions{ReadingStatus: new(BookStatusRead)}, []string{"Dune"}},
		{"reading", ListOptions{ReadingStatus: new(BookStatusReading)}, []string{"Children of Dune"}},
		{"none includes non-books", ListOptions{ReadingStatus: new(BookStatusNone)}, []string{"Blue", "99 Luftballons", "2048", "Heat", "Alpha"}},
		{"read books", ListOptions{ItemType: new(ItemTypeBook), ReadingStatus: new(BookStatusRead)}, []string{"Dune"}},
		{"movies cannot be read", ListOptions{ItemType: new(ItemTypeMovie), ReadingStatus: new(BookStatusRead)}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.opts.OwnerID = testOwnerID
			items, err := svc.List(t.Context(), tc.opts)
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			var titles []string
			for _, item := range items {
				titles = append(titles, item.Title)
			}
			if !slices.Equal(titles, tc.want) {
				t.Fatalf("titles = %q, want %q", titles, tc.want)
			}
		})
	}

	for _, tc := range []struct {
		status BookStatus
		want   LetterHistogram
		total  int
	}{
		{BookStatusRead, LetterHistogram{"D": 1}, 1},
		{BookStatusNone, LetterHistogram{"A": 1, "B": 1, "H": 1, "#": 2}, 5},
	} {
		t.Run("histogram/"+string(tc.status), func(t *testing.T) {
			got, total, err := svc.Histogram(t.Context(), HistogramOptions{OwnerID: testOwnerID, ReadingStatus: &tc.status})
			if err != nil {
				t.Fatalf("histogram: %v", err)
			}
			if total != tc.total || !maps.Equal(got, tc.want) {
				t.Fatalf("histogram = %v (total %d), want %v (total %d)", got, total, tc.want, tc.total)
			}
		})
	}
}
