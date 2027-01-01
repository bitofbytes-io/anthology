package importer

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/google/uuid"

	"anthology/internal/catalog"
	"anthology/internal/items"
)

// testOwnerID is a fixed UUID for tests
var testOwnerID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

type stubStore struct {
	listed bool
}

func (s *stubStore) List(context.Context, items.ListOptions) ([]items.Item, error) {
	s.listed = true
	return nil, nil
}

type countingCatalog struct {
	calls int
	block bool
}

func (c *countingCatalog) Lookup(ctx context.Context, query string, category catalog.Category) ([]catalog.Metadata, error) {
	c.calls++
	if c.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return []catalog.Metadata{{Title: "Title " + query, ItemType: string(items.ItemTypeBook)}}, nil
}

func titleLessRows(n int) string {
	var builder strings.Builder
	builder.WriteString("title,creator,itemType,releaseYear,pageCount,isbn13,isbn10,description,coverImage,notes\n")
	for idx := 0; idx < n; idx++ {
		fmt.Fprintf(&builder, ",,book,,,978%010d,,,,\n", idx)
	}
	return builder.String()
}

func TestPreviewStopsLookupsWhenTimeBudgetIsSpent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lookups := &countingCatalog{block: true}
		importer := NewCSVImporter(&stubStore{}, lookups)
		csv := titleLessRows(2) + "Titled Book,Author,book,,,,,,,\n"
		preview, err := importer.Preview(t.Context(), strings.NewReader(csv), testOwnerID)
		if err != nil {
			t.Fatal(err)
		}
		if lookups.calls != 1 || preview.NeedsMatch != 2 || preview.Ready != 1 {
			t.Fatalf("expected one lookup and the titled row ready, got %d lookups, %+v", lookups.calls, preview)
		}
		for _, row := range preview.Rows[:2] {
			if row.Problem != errLookupBudgetExhausted.Error() {
				t.Fatalf("unexpected lookup problem: %q", row.Problem)
			}
		}
	})
}

func TestCSVImporter_UnescapesFormulaGuardOnlyForSchemaV2Exports(t *testing.T) {
	const legacyHeader = "title,creator,itemType,releaseYear,pageCount,isbn13,isbn10,description,coverImage,notes\n"
	cases := []struct {
		name      string
		csv       string
		wantTitle string
		wantNotes string
	}{
		{
			name:      "third-party file keeps apostrophes",
			csv:       legacyHeader + "'=42,,book,,,,,,,'-draft\n",
			wantTitle: "'=42",
			wantNotes: "'-draft",
		},
		{
			name:      "schema v2 export strips formula guard",
			csv:       "schemaVersion," + legacyHeader + "2,'=42,,book,,,,,,,'-draft\n",
			wantTitle: "=42",
			wantNotes: "-draft",
		},
		{
			name:      "schema v2 export keeps a literal apostrophe value",
			csv:       "schemaVersion," + legacyHeader + "2,''=foo,,book,,,,,,,'plain\n",
			wantTitle: "'=foo",
			wantNotes: "'plain",
		},
		{
			name:      "schema v1 export is not unescaped",
			csv:       "schemaVersion," + legacyHeader + "1,'=foo,,book,,,,,,,'-draft\n",
			wantTitle: "'=foo",
			wantNotes: "'-draft",
		},
		{
			name:      "unparseable schema version is not unescaped",
			csv:       "schemaVersion," + legacyHeader + "v2,'=foo,,book,,,,,,,\n",
			wantTitle: "'=foo",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			preview, err := NewCSVImporter(&stubStore{}, nil).Preview(t.Context(), strings.NewReader(tc.csv), testOwnerID)
			if err != nil || preview.Ready != 1 {
				t.Fatalf("expected one ready row, got %+v, %v", preview, err)
			}
			input := preview.Rows[0].Item
			if input.Title != tc.wantTitle || input.Notes != tc.wantNotes {
				t.Fatalf("got title %q notes %q; want %q, %q", input.Title, input.Notes, tc.wantTitle, tc.wantNotes)
			}
		})
	}
}

func TestShippedCSVTemplateAndAmbiguousHeaders(t *testing.T) {
	data, err := os.ReadFile("../../web/public/csv-import-template.csv")
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := readRows(bytes.NewReader(data)); err != nil || len(rows) == 0 {
		t.Fatalf("template rows: %d, %v", len(rows), err)
	}
	header, err := csv.NewReader(bytes.NewReader(data)).Read()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := normalizeHeader(header); err != nil {
		t.Fatalf("template rejected: %v", err)
	}
	for _, extra := range []string{" TITLE ", "\ufefftitle", "title"} {
		if _, err := normalizeHeader(append(header, extra)); !errors.Is(err, ErrInvalidCSV) || !strings.Contains(err.Error(), "positions 1 and 11") {
			t.Fatalf("ambiguous header %q: %v", extra, err)
		}
	}
}
