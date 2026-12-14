package exporter

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"anthology/internal/items"
)

func exportRows(t *testing.T, input ...items.Item) []map[string]string {
	t.Helper()
	var buf bytes.Buffer
	if err := NewCSVExporter().Export(&buf, input); err != nil {
		t.Fatalf("export: %v", err)
	}
	records, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(records) != len(input)+1 {
		t.Fatalf("got %d records, want header and %d items", len(records), len(input))
	}
	wantHeader := []string{
		"schemaVersion", "title", "creator", "itemType", "releaseYear", "pageCount", "currentPage",
		"isbn13", "isbn10", "description", "coverImage", "format", "genre", "rating", "retailPriceUsd",
		"googleVolumeId", "platform", "ageGroup", "playerCount", "readingStatus", "readAt", "notes",
		"createdAt", "updatedAt", "seriesName", "volumeNumber", "totalVolumes",
	}
	if !slices.Equal(records[0], wantHeader) {
		t.Fatalf("header = %q, want %q", records[0], wantHeader)
	}
	rows := make([]map[string]string, len(input))
	for i, record := range records[1:] {
		rows[i] = make(map[string]string, len(wantHeader))
		for j, column := range wantHeader {
			rows[i][column] = record[j]
		}
	}
	return rows
}

func checkCells(t *testing.T, row, want map[string]string) {
	t.Helper()
	for column, value := range want {
		if got, ok := row[column]; !ok || got != value {
			t.Errorf("%s = %q, want %q", column, got, value)
		}
	}
}

func TestCSVExporter_EmptyExportHasOnlyHeader(t *testing.T) {
	exportRows(t)
}

func TestCSVExporter_BookAndGame(t *testing.T) {
	readAt := time.Date(2023, 6, 15, 0, 0, 0, 0, time.UTC)
	book := items.Item{
		Title: "Test Book", Creator: "Test Author", ItemType: items.ItemTypeBook,
		ReleaseYear: new(2020), PageCount: new(320), ISBN13: "9780000000001", ISBN10: "0000000001",
		Description: "A test book", CoverImage: "https://example.com/cover.jpg",
		Format: items.FormatHardcover, Genre: items.GenreFiction, Rating: new(5),
		RetailPriceUsd: new(24.99), GoogleVolumeId: "vol123",
		ReadingStatus: items.BookStatusRead, ReadAt: &readAt, Notes: "Great book!",
		SeriesName: "Saga", VolumeNumber: new(2), TotalVolumes: new(5),
	}
	game := items.Item{
		Title: "Test Game", Creator: "Game Studio", ItemType: items.ItemTypeGame,
		ReleaseYear: new(2019), Platform: "Nintendo Switch", AgeGroup: "Everyone", PlayerCount: "1-4",
		Notes: "Fun game", CreatedAt: readAt, UpdatedAt: readAt,
	}

	rows := exportRows(t, book, game)
	checkCells(t, rows[0], map[string]string{
		"schemaVersion": "2", "title": "Test Book", "creator": "Test Author", "itemType": "book",
		"releaseYear": "2020", "pageCount": "320", "isbn13": "9780000000001", "isbn10": "0000000001",
		"description": "A test book", "coverImage": "https://example.com/cover.jpg",
		"format": "HARDCOVER", "genre": "FICTION", "rating": "5", "retailPriceUsd": "24.99", "googleVolumeId": "vol123",
		"readingStatus": "read", "readAt": "2023-06-15T00:00:00Z", "notes": "Great book!",
		"seriesName": "Saga", "volumeNumber": "2", "totalVolumes": "5",
	})
	checkCells(t, rows[1], map[string]string{
		"schemaVersion": "2", "title": "Test Game", "creator": "Game Studio", "itemType": "game",
		"releaseYear": "2019", "platform": "Nintendo Switch", "ageGroup": "Everyone", "playerCount": "1-4",
		"notes": "Fun game", "createdAt": "2023-06-15T00:00:00Z", "updatedAt": "2023-06-15T00:00:00Z",
	})
}

func TestCSVExporter_ZeroValuesExportAsEmpty(t *testing.T) {
	row := exportRows(t, items.Item{ReleaseYear: new(0), PageCount: new(0)})[0]
	checkCells(t, row, map[string]string{"releaseYear": "", "pageCount": ""})
}

func TestCSVExporter_SpecialCharactersInFields(t *testing.T) {
	book := items.Item{
		Title: "Book with, comma", Creator: `Author "Quoted"`,
		Description: "Line 1\nLine 2", Notes: `Note with "quotes" and, commas`,
	}
	checkCells(t, exportRows(t, book)[0], map[string]string{
		"title": book.Title, "creator": book.Creator, "description": book.Description, "notes": book.Notes,
	})
}

func TestCSVExporter_EscapesFormulaCells(t *testing.T) {
	book := items.Item{
		Title: `=HYPERLINK("https://example.com")`, Creator: "+cmd", Description: "@risk", Notes: "-formula",
	}
	checkCells(t, exportRows(t, book)[0], map[string]string{
		"title": "'" + book.Title, "creator": "'+cmd", "description": "'@risk", "notes": "'-formula",
	})
}

func TestCSVExporter_OmitsDataURICovers(t *testing.T) {
	row := exportRows(t, items.Item{CoverImage: "data:image/png;base64,iVBORw0KGgo="})[0]
	checkCells(t, row, map[string]string{"coverImage": ""})
}

func TestUnescapeCSVCellReversesSanitize(t *testing.T) {
	values := []string{"", "plain", "'plain", "=1+1", "-dash", "+plus", "@at", "\tTab", "'=quoted", "''-twice", "'", "''"}
	for _, value := range values {
		if got := UnescapeCSVCell(sanitizeCSVCell(value)); got != value {
			t.Errorf("round trip of %q produced %q", value, got)
		}
	}
	if got := UnescapeCSVCell("'plain"); got != "'plain" {
		t.Errorf("expected apostrophe without formula trigger to be kept, got %q", got)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestExportReportsFinalFlushFailure(t *testing.T) {
	if err := NewCSVExporter().Export(failingWriter{}, nil); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected final flush error, got %v", err)
	}
}
