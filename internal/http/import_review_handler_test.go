package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"anthology/internal/auth"
	"anthology/internal/catalog"
	"anthology/internal/config"
	"anthology/internal/importer"
	"anthology/internal/items"
	"anthology/internal/metrics"
	"anthology/internal/platform/testdb"
)

func newPreviewHandler(store importer.ItemStore) *ItemHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewItemHandler(nil, nil, importer.NewCSVImporter(store, nil), logger)
}

func ownedItems(t *testing.T, service *items.Service, owner uuid.UUID) []items.Item {
	t.Helper()
	list, err := service.List(context.Background(), items.ListOptions{OwnerID: owner})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	return list
}

func TestItemHandlerPreviewCSVImportReportsNonFinitePricesPerRow(t *testing.T) {
	store := &csvStoreStub{}
	handler := newPreviewHandler(store)
	csv := strings.Join([]string{
		"title,creator,itemType,releaseYear,pageCount,isbn13,isbn10,description,coverImage,notes,retailPriceUsd",
		"Valid,,book,,,,,,,,12.34",
		"Not a number,,book,,,,,,,,NaN",
		"Plus infinity,,book,,,,,,,,+Inf",
		"Minus infinity,,book,,,,,,,,-Inf",
		"Spelled out,,book,,,,,,,,Infinity",
	}, "\n")
	rec := httptest.NewRecorder()

	handler.PreviewCSVImport(rec, reqWithUser(newMultipartCSVRequest(t, csv)))

	if rec.Code != http.StatusOK || !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("expected a valid JSON preview, got %d %q", rec.Code, rec.Body.String())
	}
	var preview importer.Preview
	if err := json.Unmarshal(rec.Body.Bytes(), &preview); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if preview.Ready != 1 || preview.NeedsMatch != 4 || preview.Rows[0].Status != importer.RowReady {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if price := preview.Rows[0].Item.RetailPriceUsd; price == nil || *price != 12.34 {
		t.Fatalf("valid row lost its price: %+v", preview.Rows[0].Item)
	}
	for _, row := range preview.Rows[1:] {
		if row.Status != importer.RowNeedsMatch || row.Problem != "retailPriceUsd must be a finite number" || row.Item != nil {
			t.Fatalf("row %d: got %s %q", row.Row, row.Status, row.Problem)
		}
	}
	if store.ownerID != testOwnerID {
		t.Fatalf("preview checked the wrong library: %s", store.ownerID)
	}
}

const validPreviewCSV = "title,creator,itemType,releaseYear,pageCount,isbn13,isbn10,description,coverImage,notes\nTitle,,book,,,,,,,Notes"

func TestItemHandlerPreviewCSVImportValidatesFiles(t *testing.T) {
	handler := newPreviewHandler(&csvStoreStub{})
	rec := httptest.NewRecorder()
	handler.PreviewCSVImport(rec, reqWithUser(newMultipartCSVRequest(t, "title,itemType\nbad,csv\n")))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}

	csv := validPreviewCSV + strings.Repeat(" ", int(maxCSVUploadBytes)-len(validPreviewCSV))
	rec = httptest.NewRecorder()
	handler.PreviewCSVImport(rec, reqWithUser(newMultipartCSVRequest(t, csv)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200 at the file limit, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.PreviewCSVImport(rec, reqWithUser(newMultipartCSVRequest(t, csv+" ")))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status 413, got %d", rec.Code)
	}
}

func TestItemHandlerPreviewCSVImportRejectsOversizedMultipartRequest(t *testing.T) {
	handler := newPreviewHandler(&csvStoreStub{})
	handler.metrics = metrics.New()

	// Exceed the request limit without exceeding the CSV file limit.
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "import.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(file, validPreviewCSV); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("padding", strings.Repeat("x", int(maxCSVRequestBytes))); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, csvImportPreviewPath, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()

	handler.PreviewCSVImport(rec, reqWithUser(req))

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status 413, got %d: %s", rec.Code, rec.Body.String())
	}
	var response map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	want := fmt.Sprintf("CSV upload is too large (max %d bytes)", maxCSVUploadBytes)
	if response["error"] != want {
		t.Errorf("error = %q, want %q", response["error"], want)
	}
	const wantMetric = `anthology_uploads_total{result="too_large"} 1`
	if !strings.Contains(scrapeMetrics(t, handler.metrics), wantMetric+"\n") {
		t.Errorf("metrics output missing %q", wantMetric)
	}
}

func commitRequest(owner uuid.UUID, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, csvImportCommitPath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return reqWithOwner(req, owner)
}

func TestItemHandlerCommitCSVImportSavesReviewedItems(t *testing.T) {
	service, owner := newItemService(t)
	handler := NewItemHandler(service, nil, importer.NewCSVImporter(service, nil), slog.New(slog.NewTextHandler(io.Discard, nil)))
	body := `{"rows":[
		{"row":3,"item":{"title":"Reviewed","creator":"Author","itemType":"book","googleVolumeId":"vol-1","createdAt":"2024-01-01T00:00:00Z"}},
		{"row":2,"item":{"title":"Movie","itemType":"movie"}}
	]}`
	rec := httptest.NewRecorder()

	handler.CommitCSVImport(rec, commitRequest(owner, body))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var result importer.CommitResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if result.Added != 2 || result.Rows[0].Row != 2 || result.Rows[1].Row != 3 {
		t.Fatalf("unexpected result: %+v", result)
	}
	saved := ownedItems(t, service, owner)
	if len(saved) != 2 {
		t.Fatalf("expected items saved for the signed-in user, got %d", len(saved))
	}
	idx := slices.IndexFunc(saved, func(item items.Item) bool { return item.Title == "Reviewed" })
	if idx < 0 || saved[idx].GoogleVolumeId != "vol-1" || saved[idx].CreatedAt.UTC().Year() != 2024 {
		t.Fatalf("reviewed fields not kept: %+v", saved)
	}
}

func TestItemHandlerCommitCSVImportRejectsBadRequestsBeforeSaving(t *testing.T) {
	cases := map[string]struct {
		body string
		code int
	}{
		"owner in body":  {`{"rows":[{"row":2,"item":{"title":"A","itemType":"book","ownerId":"00000000-0000-0000-0000-000000000002"}}]}`, http.StatusBadRequest},
		"unknown field":  {`{"rows":[],"lookup":true}`, http.StatusBadRequest},
		"no rows":        {`{"rows":[]}`, http.StatusBadRequest},
		"repeated rows":  {`{"rows":[{"row":2,"item":{"title":"A","itemType":"book"}},{"row":2,"item":{"title":"B","itemType":"book"}}]}`, http.StatusBadRequest},
		"malformed json": {`{"rows":`, http.StatusBadRequest},
		"too large":      {`{"rows":[{"row":2,"item":{"title":"` + strings.Repeat("a", int(maxImportCommitBytes)) + `","itemType":"book"}}]}`, http.StatusRequestEntityTooLarge},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			service, owner := newItemService(t)
			handler := NewItemHandler(service, nil, importer.NewCSVImporter(service, nil), slog.New(slog.NewTextHandler(io.Discard, nil)))
			rec := httptest.NewRecorder()
			handler.CommitCSVImport(rec, commitRequest(owner, tc.body))
			if rec.Code != tc.code {
				t.Fatalf("expected status %d, got %d: %s", tc.code, rec.Code, rec.Body.String())
			}
			if got := len(ownedItems(t, service, owner)); got != 0 {
				t.Fatalf("expected nothing saved, found %d", got)
			}
		})
	}
}

func TestItemHandlerCommitCSVImportUnavailable(t *testing.T) {
	handler := NewItemHandler(nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	rec := httptest.NewRecorder()
	handler.CommitCSVImport(rec, commitRequest(testOwnerID, `{"rows":[]}`))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("expected status 501, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.PreviewCSVImport(rec, reqWithUser(newMultipartCSVRequest(t, "title\nA\n")))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("expected status 501, got %d", rec.Code)
	}
}

func TestItemHandlerCommitCSVImportRefusesUnsafeStore(t *testing.T) {
	// The plain Repository interface hides exclusive inserts.
	db := testdb.Open(t)
	owner := testdb.CreateOwner(t, db)
	service := items.NewService(struct{ items.Repository }{items.NewPostgresRepository(db)})
	handler := NewItemHandler(service, nil, importer.NewCSVImporter(service, nil), slog.New(slog.NewTextHandler(io.Discard, nil)))
	rec := httptest.NewRecorder()
	handler.CommitCSVImport(rec, commitRequest(owner, `{"rows":[{"row":2,"item":{"title":"A","itemType":"book"}}]}`))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("expected status 501, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := len(ownedItems(t, service, owner)); got != 0 {
		t.Fatalf("refused commit saved %d items", got)
	}
}

// TestImportReviewRoundTripThroughRouter previews and commits through the real
// router, as the browser does, against a fake Google Books upstream.
func TestImportReviewRoundTripThroughRouter(t *testing.T) {
	const origin = "http://localhost:4200"
	service, owner := newItemService(t)

	var lookups atomic.Int32
	books := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lookups.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"items":[{"id":"vol-1","volumeInfo":{"title":"Looked Up Book","authors":["Catalog Author"],"industryIdentifiers":[{"type":"ISBN_13","identifier":"9780000000100"}]}}]}`)
	}))
	defer books.Close()

	user := &auth.User{ID: owner, Email: "reader@example.test"}
	authService := auth.NewService(repoWithSession(user), time.Hour, nil)
	catalogService := catalog.NewService(books.Client(), catalog.WithGoogleBooksBaseURL(books.URL))
	router := NewRouter(
		config.Config{Environment: "development", AllowedOrigins: []string{origin}},
		service, catalogService, nil, authService, nil, nil,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		nil,
	)
	send := func(req *http.Request) *httptest.ResponseRecorder {
		req.Header.Set("Origin", origin)
		addRequestCookie(req, sessionCookieName, "token")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	csv := strings.Join([]string{
		"title,creator,itemType,releaseYear,pageCount,isbn13,isbn10,description,coverImage,notes",
		"Ready Book,Author,book,2020,,,,,,",
		",,book,,,9780000000100,,,,CSV note",
		"ready book,,movie,,,,,,,",
	}, "\n")
	legacy := newMultipartCSVRequest(t, validPreviewCSV)
	legacy.URL.Path = "/api/items/import"
	if rec := send(legacy); rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("unexpected response to direct CSV import: %d %s", rec.Code, rec.Body)
	}

	preview := func() importer.Preview {
		t.Helper()
		rec := send(newMultipartCSVRequest(t, csv))
		if rec.Code != http.StatusOK {
			t.Fatalf("preview: status %d: %s", rec.Code, rec.Body.String())
		}
		var result importer.Preview
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatalf("decode preview: %v", err)
		}
		return result
	}

	first := preview()
	if got := len(ownedItems(t, service, owner)); got != 0 {
		t.Fatalf("preview saved %d items", got)
	}
	if first.Ready != 1 || first.Duplicates != 1 || first.NeedsMatch != 1 || len(first.Rows[1].Candidates) != 1 {
		t.Fatalf("unexpected first preview: %+v", first)
	}
	body, err := json.Marshal(importer.CommitRequest{Rows: []importer.ReviewedRow{
		{Row: first.Rows[0].Row, Item: *first.Rows[0].Item},
		{Row: first.Rows[1].Row, Item: first.Rows[1].Candidates[0].Item},
	}})
	if err != nil {
		t.Fatalf("encode commit: %v", err)
	}
	lookupsBeforeCommit := lookups.Load()
	commit := httptest.NewRequest(http.MethodPost, csvImportCommitPath, bytes.NewReader(body))
	commit.Header.Set("Content-Type", "application/json")
	rec := send(commit)
	if rec.Code != http.StatusOK {
		t.Fatalf("commit: status %d: %s", rec.Code, rec.Body.String())
	}
	var result importer.CommitResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode commit: %v", err)
	}
	if result.Added != 2 || lookups.Load() != lookupsBeforeCommit {
		t.Fatalf("expected 2 added without lookups, got %+v and %d lookups", result, lookups.Load()-lookupsBeforeCommit)
	}
	saved := ownedItems(t, service, owner)
	if len(saved) != 2 {
		t.Fatalf("expected 2 saved items, got %d", len(saved))
	}

	second := preview()
	if second.Ready != 0 || second.Duplicates != 2 || len(second.Rows[1].Candidates[0].LibraryMatches) == 0 {
		t.Fatalf("a new preview must show saved rows as duplicates, got %+v", second)
	}
}

func TestImportReviewRoutesRequireAuthAndSameOrigin(t *testing.T) {
	const origin = "http://localhost:4200"
	router := NewRouter(
		config.Config{Environment: "development", AllowedOrigins: []string{origin}},
		items.NewService(nil),
		nil,
		nil,
		nil,
		nil,
		nil,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		nil,
	)
	for _, path := range []string{csvImportPreviewPath, csvImportCommitPath} {
		t.Run(path, func(t *testing.T) {
			crossSite := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
			crossSite.Header.Set("Origin", "https://evil.example")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, crossSite)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("cross-site request: expected 403, got %d", rec.Code)
			}

			anonymous := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
			anonymous.Header.Set("Origin", origin)
			rec = httptest.NewRecorder()
			router.ServeHTTP(rec, anonymous)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("anonymous request: expected 401, got %d", rec.Code)
			}
		})
	}
}

func TestPreviewCatalogDrafts(t *testing.T) {
	store := &csvStoreStub{}
	handler := newPreviewHandler(store)
	req := commitRequest(testOwnerID, `{"rows":[{"source":"search","row":2,"item":{"itemType":"book","title":"  Foundation  ","createdAt":"2024-01-01T00:00:00Z"}}]}`)
	req.URL.Path = "/api/items/import/drafts"
	rec := httptest.NewRecorder()
	handler.PreviewDrafts(rec, req)
	var results []importer.Candidate
	if err := json.Unmarshal(rec.Body.Bytes(), &results); err != nil || rec.Code != http.StatusOK || len(results) != 1 || results[0].Item.Title != "Foundation" || results[0].Item.CreatedAt != nil || len(results[0].Keys) == 0 {
		t.Fatalf("draft preview: %d %s", rec.Code, rec.Body.String())
	}
	if store.ownerID != testOwnerID {
		t.Fatalf("draft preview checked the wrong library: %s", store.ownerID)
	}
}
