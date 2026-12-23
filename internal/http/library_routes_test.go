package http

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"anthology/internal/auth"
	"anthology/internal/config"
	"anthology/internal/items"
	"anthology/internal/platform/testdb"
	"anthology/internal/shelves"
)

func TestLibraryRoutes(t *testing.T) {
	const origin = "http://localhost:4200"
	db := testdb.Open(t)
	owner := testdb.CreateOwner(t, db)
	repo := items.NewPostgresRepository(db)
	library := items.NewService(repo)
	storage := shelves.NewService(shelves.NewPostgresRepository(db), repo, nil, library)
	sessions := auth.NewService(repoWithSession(&auth.User{ID: owner, Email: "reader@example.test"}), time.Hour, nil)
	router := NewRouter(config.Config{Environment: "development", AllowedOrigins: []string{origin}}, library, nil, storage, sessions, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	shelf, err := storage.CreateShelf(t.Context(), shelves.CreateShelfInput{Name: "Study", PhotoURL: "https://example.com/shelf.jpg"}, owner)
	if err != nil {
		t.Fatal(err)
	}
	add := func(owner uuid.UUID) string {
		book, err := library.Create(t.Context(), items.CreateItemInput{OwnerID: owner, Title: "Dune", ItemType: items.ItemTypeBook, SeriesName: "Saga"})
		if err != nil {
			t.Fatal(err)
		}
		return book.ID.String()
	}
	id, other := add(owner), add(testdb.CreateOwner(t, db))
	location := "/shelves/" + shelf.Shelf.ID.String()
	assignments := location + "/slots/" + shelf.Slots[0].ID.String() + "/items"
	second, err := storage.CreateShelf(t.Context(), shelves.CreateShelfInput{Name: "Bedroom", PhotoURL: "https://example.com/shelf.jpg"}, owner)
	if err != nil {
		t.Fatal(err)
	}
	secondSlot := "/shelves/" + second.Shelf.ID.String() + "/slots/" + second.Slots[0].ID.String() + "/items"
	place := `{"itemId":"` + id + `","requireUnshelved":true}`
	for _, tc := range []struct {
		method, path, body string
		status             int
		contains           string
	}{
		{"GET", "/items/" + other, "", 404, "item not found"},
		{"GET", "/items/" + id, "", 200, "Dune"},
		{"GET", "/items/duplicates?title=dune", "", 200, id},
		{"GET", "/items/histogram", "", 200, `"total":1`},
		{"POST", "/items/" + id + "/resync", "", 501, "not available"},
		{"GET", "/series", "", 200, `"ownedCount":1`},
		{"GET", "/series/detail?name=Saga", "", 200, id},
		{"GET", "/shelves", "", 200, "Study"},
		{"GET", location, "", 200, shelf.Slots[0].ID.String()},
		{"POST", assignments, `{"itemId":"` + id + `"}`, 200, id},
		{"POST", assignments, place, 200, id},
		{"POST", secondSlot, place, 409, "placement changed"},
		{"GET", "/items?type=book&shelf_status=on", "", 200, id},
		{"GET", "/items/export?type=book&shelf_status=on", "", 200, "Dune"},
		{"DELETE", assignments + "/" + id + "?placementId=%zz", "", 400, "invalid placement query"},
		{"DELETE", assignments + "/" + id + "?placementId=", "", 400, "invalid placement id"},
		{"DELETE", assignments + "/" + id + "?placementId=" + uuid.NewString(), "", 409, "placement changed"},
		{"DELETE", assignments + "/" + id, "", 200, "unplaced"},
		{"GET", "/items?shelf_status=on", "", 200, `"items":[]`},
		{"POST", secondSlot, place, 200, id},
		{"DELETE", "/series/detail?name=Saga", "", 200, `"itemsUpdated":1`},
		{"DELETE", "/series/detail?name=Saga", "", 404, "series not found"},
		{"DELETE", "/items/" + id, "", 204, ""},
	} {
		req := httptest.NewRequest(tc.method, "/api"+tc.path, strings.NewReader(tc.body))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		addRequestCookie(req, sessionCookieName, "token")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.contains) {
			t.Fatalf("%s %s: %d %s, want %d containing %q", tc.method, tc.path, rec.Code, rec.Body, tc.status, tc.contains)
		}
	}
}
