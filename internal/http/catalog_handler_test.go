package http

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"anthology/internal/catalog"
)

type mockCatalogService struct {
	metadata     []catalog.Metadata
	err          error
	called       bool
	lastQuery    string
	lastCategory catalog.Category
}

func (m *mockCatalogService) Lookup(_ context.Context, query string, category catalog.Category) ([]catalog.Metadata, error) {
	m.called = true
	m.lastQuery = query
	m.lastCategory = category
	return m.metadata, m.err
}

func newTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

func TestCatalogHandlerLookupSuccess(t *testing.T) {
	mockService := &mockCatalogService{
		metadata: []catalog.Metadata{{Title: "Title", Creator: "Author", ItemType: "book"}},
	}
	handler := NewCatalogHandler(mockService, newTestLogger())

	req := httptest.NewRequest(http.MethodGet, "/api/catalog/lookup?query=test&category=book", nil)
	rr := httptest.NewRecorder()

	handler.Lookup(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	if mockService.lastQuery != "test" || mockService.lastCategory != catalog.CategoryBook {
		t.Fatalf("service should receive query and category, got %s, %s", mockService.lastQuery, mockService.lastCategory)
	}
}

func TestCatalogHandlerLookupErrors(t *testing.T) {
	for _, tc := range []struct {
		name, params string
		err          error
		status       int
	}{
		{"missing query", "category=book", nil, http.StatusBadRequest},
		{"missing category", "query=test", nil, http.StatusBadRequest},
		{"invalid query", "query=test&category=book", catalog.ErrInvalidQuery, http.StatusBadRequest},
		{"not found", "query=test&category=book", catalog.ErrNotFound, http.StatusNotFound},
		{"unsupported", "query=test&category=game", catalog.ErrUnsupportedCategory, http.StatusBadRequest},
		{"server error", "query=test&category=book", errors.New("boom"), http.StatusBadGateway},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lookup := &mockCatalogService{err: tc.err}
			req := httptest.NewRequest(http.MethodGet, "/api/catalog/lookup?"+tc.params, nil)
			rr := httptest.NewRecorder()
			NewCatalogHandler(lookup, newTestLogger()).Lookup(rr, req)
			if rr.Code != tc.status {
				t.Fatalf("status = %d, want %d", rr.Code, tc.status)
			}
			if want := tc.err != nil; lookup.called != want {
				t.Fatalf("lookup called = %v, want %v", lookup.called, want)
			}
		})
	}
}
