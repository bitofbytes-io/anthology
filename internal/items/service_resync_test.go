package items

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"anthology/internal/catalog"

	"github.com/google/uuid"
)

const (
	resyncISBNA = "9780135957059"
	resyncISBNB = "9780262033848"
)

// newResyncCatalog serves one Google Books volume per ISBN, "vol-<isbn>", and
// calls onLookup before answering each ISBN search.
func newResyncCatalog(t *testing.T, onLookup func(isbn string)) *catalog.Service {
	t.Helper()
	books := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		isbn := strings.TrimPrefix(r.URL.Query().Get("q"), "isbn:")
		onLookup(isbn)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{
			"id":         "vol-" + isbn,
			"volumeInfo": map[string]any{"title": "Book " + isbn, "categories": []string{"Fiction"}, "industryIdentifiers": []any{map[string]string{"type": "ISBN_13", "identifier": isbn}}},
			"saleInfo":   map[string]any{"retailPrice": map[string]any{"amount": 12.5, "currencyCode": "USD"}},
		}}})
	}))
	t.Cleanup(books.Close)
	return catalog.NewService(books.Client(), catalog.WithGoogleBooksBaseURL(books.URL))
}

func newResyncBook(t *testing.T, repo *InMemoryRepository) Item {
	t.Helper()
	now := time.Now().UTC()
	item, err := repo.Create(context.Background(), Item{ID: uuid.New(), OwnerID: testOwnerID, Title: "Book", ItemType: ItemTypeBook, ISBN13: resyncISBNA, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return item
}

// A book turned into a game during the lookup must not get book-only fields back.
func TestResyncMetadataRejectsItemThatStoppedBeingABook(t *testing.T) {
	ctx := context.Background()
	repo := NewInMemoryRepository(nil)
	svc := NewService(repo)
	item := newResyncBook(t, repo)
	catalogSvc := newResyncCatalog(t, func(string) {
		if _, err := svc.Update(ctx, item.ID, testOwnerID, patchOf(t, map[string]any{"itemType": ItemTypeGame})); err != nil {
			t.Errorf("concurrent update: %v", err)
		}
	})

	if _, err := svc.ResyncMetadata(ctx, item.ID, testOwnerID, catalogSvc); !errors.Is(err, ErrValidation) {
		t.Fatalf("ResyncMetadata = %v; want validation error", err)
	}
	stored, err := repo.Get(ctx, item.ID, testOwnerID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if stored.ItemType != ItemTypeGame || stored.GoogleVolumeId != "" || stored.Genre != "" || stored.RetailPriceUsd != nil {
		t.Fatalf("stored %+v; want a game without book metadata", stored)
	}
}

// Metadata looked up for the old ISBN must not be saved after the ISBN changes;
// the resync repeats the lookup for the new one.
func TestResyncMetadataRetriesWhenIdentifiersChange(t *testing.T) {
	ctx := context.Background()
	repo := NewInMemoryRepository(nil)
	svc := NewService(repo)
	item := newResyncBook(t, repo)
	var lookups []string
	catalogSvc := newResyncCatalog(t, func(isbn string) {
		lookups = append(lookups, isbn)
		if len(lookups) > 1 {
			return
		}
		if _, err := svc.Update(ctx, item.ID, testOwnerID, patchOf(t, map[string]any{"isbn13": resyncISBNB})); err != nil {
			t.Errorf("concurrent update: %v", err)
		}
	})

	resynced, err := svc.ResyncMetadata(ctx, item.ID, testOwnerID, catalogSvc)
	if err != nil {
		t.Fatalf("ResyncMetadata: %v", err)
	}
	if resynced.ISBN13 != resyncISBNB || resynced.GoogleVolumeId != "vol-"+resyncISBNB {
		t.Fatalf("resynced ISBN %q, volume %q; want metadata for the new ISBN", resynced.ISBN13, resynced.GoogleVolumeId)
	}
	if want := []string{resyncISBNA, resyncISBNB}; strings.Join(lookups, ",") != strings.Join(want, ",") {
		t.Fatalf("lookups %v; want %v", lookups, want)
	}
}

// A resync that keeps losing to identifier edits gives up instead of looping.
func TestResyncMetadataGivesUpWhenIdentifiersKeepChanging(t *testing.T) {
	ctx := context.Background()
	repo := NewInMemoryRepository(nil)
	svc := NewService(repo)
	item := newResyncBook(t, repo)
	lookups := 0
	catalogSvc := newResyncCatalog(t, func(isbn string) {
		lookups++
		next := resyncISBNA
		if isbn == resyncISBNA {
			next = resyncISBNB
		}
		if _, err := svc.Update(ctx, item.ID, testOwnerID, patchOf(t, map[string]any{"isbn13": next})); err != nil {
			t.Errorf("concurrent update: %v", err)
		}
	})

	if _, err := svc.ResyncMetadata(ctx, item.ID, testOwnerID, catalogSvc); !errors.Is(err, ErrValidation) {
		t.Fatalf("ResyncMetadata = %v; want validation error", err)
	}
	if lookups != resyncAttempts {
		t.Fatalf("lookups = %d; want %d", lookups, resyncAttempts)
	}
	stored, err := repo.Get(ctx, item.ID, testOwnerID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if stored.GoogleVolumeId != "" {
		t.Fatalf("stored volume %q; want none saved", stored.GoogleVolumeId)
	}
}
