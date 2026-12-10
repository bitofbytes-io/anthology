package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLookupBookByQueryReturnsMetadata(t *testing.T) {
	t.Parallel()
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/volumes" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		values := r.URL.Query()
		if got := values.Get("q"); got != "example keywords" {
			t.Fatalf("expected q=example keywords, got %s", got)
		}
		if got := values.Get("maxResults"); got != "5" {
			t.Fatalf("expected maxResults=5, got %s", got)
		}
		if values.Has("key") {
			t.Fatalf("expected API key to be omitted from the query string, got %s", r.URL.RawQuery)
		}
		if got := r.Header.Get("X-Goog-Api-Key"); got != "test-key" {
			t.Fatalf("expected X-Goog-Api-Key header to be set, got %q", got)
		}

		resp := googleBooksResponse{
			Items: []googleVolume{
				{
					ID: "abc",
					VolumeInfo: googleVolumeInfo{
						Title:         "Example Title",
						Authors:       []string{"Author One", "Author Two"},
						Description:   "Full description",
						PublishedDate: "2001-09-17",
						PageCount:     352,
						IndustryIdentifiers: []googleIndustryIdentifier{
							{Type: "ISBN_13", Identifier: "9781234567897"},
							{Type: "ISBN_10", Identifier: "1234567890"},
						},
						ImageLinks: googleImageLinks{
							Thumbnail: "http://books.google.com/thumbnail.jpg",
						},
					},
				},
			},
		}

		return jsonResponse(t, http.StatusOK, resp), nil
	})
	svc := NewService(client, WithGoogleBooksBaseURL("http://example.test"), WithGoogleBooksAPIKey("test-key"))

	results, err := svc.Lookup(context.Background(), "example keywords", CategoryBook)
	if err != nil {
		t.Fatalf("lookup failed: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	entry := results[0]
	if entry.Title != "Example Title" {
		t.Fatalf("expected title to be populated, got %q", entry.Title)
	}
	if entry.Creator != "Author One, Author Two" {
		t.Fatalf("expected creator to match authors, got %q", entry.Creator)
	}
	if entry.PageCount == nil || *entry.PageCount != 352 {
		t.Fatalf("expected page count to be set, got %+v", entry.PageCount)
	}
	if entry.ReleaseYear == nil || *entry.ReleaseYear != 2001 {
		t.Fatalf("expected release year 2001, got %+v", entry.ReleaseYear)
	}
	if entry.ISBN13 != "9781234567897" || entry.ISBN10 != "1234567890" {
		t.Fatalf("expected both ISBNs to be set, got %q, %q", entry.ISBN13, entry.ISBN10)
	}
	if entry.CoverImage != "https://books.google.com/thumbnail.jpg" {
		t.Fatalf("expected cover image to be normalized, got %q", entry.CoverImage)
	}
}

func TestLookupBookLeavesGenreEmptyWhenCategoriesMissing(t *testing.T) {
	t.Parallel()
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		resp := googleBooksResponse{
			Items: []googleVolume{
				{
					ID: "no-categories",
					VolumeInfo: googleVolumeInfo{
						Title:         "Example Title",
						Authors:       []string{"Author One"},
						Description:   "Full description",
						PublishedDate: "2001-09-17",
						PageCount:     352,
						IndustryIdentifiers: []googleIndustryIdentifier{
							{Type: "ISBN_13", Identifier: "9781234567897"},
						},
						ImageLinks: googleImageLinks{
							Thumbnail: "https://books.google.com/thumbnail.jpg",
						},
						// Categories intentionally omitted (nil) to simulate Google Books volumes
						// that provide no category information.
					},
				},
			},
		}

		return jsonResponse(t, http.StatusOK, resp), nil
	})
	svc := NewService(client, WithGoogleBooksBaseURL("http://example.test"), WithGoogleBooksAPIKey("test-key"))
	results, err := svc.Lookup(context.Background(), "example keywords", CategoryBook)
	if err != nil {
		t.Fatalf("lookup failed: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	if results[0].Genre != "" {
		t.Fatalf("expected empty genre when categories are missing, got %q", results[0].Genre)
	}
}

func TestLookupBookLeavesGenreEmptyWhenCategoriesUnmatched(t *testing.T) {
	t.Parallel()
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		resp := googleBooksResponse{
			Items: []googleVolume{
				{
					ID: "unmatched-categories",
					VolumeInfo: googleVolumeInfo{
						Title:         "Example Title",
						Authors:       []string{"Author One"},
						PublishedDate: "2001-09-17",
						IndustryIdentifiers: []googleIndustryIdentifier{
							{Type: "ISBN_13", Identifier: "9781234567897"},
						},
						Categories: []string{"Totally Unrelated Category"},
					},
				},
			},
		}

		return jsonResponse(t, http.StatusOK, resp), nil
	})
	svc := NewService(client, WithGoogleBooksBaseURL("http://example.test"), WithGoogleBooksAPIKey("test-key"))
	results, err := svc.Lookup(context.Background(), "example keywords", CategoryBook)
	if err != nil {
		t.Fatalf("lookup failed: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	if results[0].Genre != "" {
		t.Fatalf("expected empty genre when categories are unmatched, got %q", results[0].Genre)
	}
}

func TestLookupBookByISBNFillsMissingIdentifiers(t *testing.T) {
	t.Parallel()
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		values := r.URL.Query()
		if got := values.Get("q"); got != "isbn:1234567890" {
			t.Fatalf("expected ISBN query, got %s", got)
		}
		if got := values.Get("maxResults"); got != "1" {
			t.Fatalf("expected maxResults=1, got %s", got)
		}

		resp := googleBooksResponse{
			Items: []googleVolume{
				{
					ID: "isbn-volume",
					VolumeInfo: googleVolumeInfo{
						Title:         "ISBN Lookup",
						Authors:       []string{"Solo Author"},
						Subtitle:      "Subtitle",
						PublishedDate: "1998",
						PageCount:     200,
						IndustryIdentifiers: []googleIndustryIdentifier{
							{Type: "ISBN_13", Identifier: "9781111111111"},
						},
						ImageLinks: googleImageLinks{
							SmallThumbnail: "https://books.google.com/small-thumb.jpg",
						},
					},
				},
			},
		}
		return jsonResponse(t, http.StatusOK, resp), nil
	})
	svc := NewService(client, WithGoogleBooksBaseURL("http://example.test"), WithGoogleBooksAPIKey("test-key"))
	results, err := svc.Lookup(context.Background(), "1234567890", CategoryBook)
	if err != nil {
		t.Fatalf("lookup failed: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	entry := results[0]
	if entry.ISBN10 != "1234567890" {
		t.Fatalf("expected ISBN10 to fall back to query value, got %q", entry.ISBN10)
	}
	if entry.ISBN13 != "9781111111111" {
		t.Fatalf("expected ISBN13 from response, got %q", entry.ISBN13)
	}
	if entry.Description != "Subtitle" {
		t.Fatalf("expected subtitle fallback for description, got %q", entry.Description)
	}
	if entry.CoverImage != "https://books.google.com/small-thumb.jpg" {
		t.Fatalf("expected cover image to match link, got %q", entry.CoverImage)
	}
}

func TestLookupBookByQueryReturnsNotFoundWhenEmpty(t *testing.T) {
	t.Parallel()
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		return jsonResponse(t, http.StatusOK, googleBooksResponse{}), nil
	})
	svc := NewService(client, WithGoogleBooksBaseURL("http://example.test"), WithGoogleBooksAPIKey("test-key"))
	_, err := svc.Lookup(context.Background(), "unknown", CategoryBook)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestGoogleBooksAPIKeyNeverAppearsInURLOrErrors(t *testing.T) {
	t.Parallel()
	const secret = "super-secret-key"
	var seenURLs []string
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		seenURLs = append(seenURLs, r.URL.String())
		return nil, errors.New("connection refused")
	})
	svc := NewService(client, WithGoogleBooksBaseURL("http://example.test"), WithGoogleBooksAPIKey(secret))

	_, lookupErr := svc.Lookup(context.Background(), "example keywords", CategoryBook)
	if lookupErr == nil {
		t.Fatal("expected lookup error")
	}
	_, volumeErr := svc.LookupByVolumeID(context.Background(), "vol-1")
	if volumeErr == nil {
		t.Fatal("expected volume lookup error")
	}

	for _, err := range []error{lookupErr, volumeErr} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaks API key: %v", err)
		}
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			t.Fatalf("expected *url.Error to be unwrapped, got %v", err)
		}
	}
	if len(seenURLs) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(seenURLs))
	}
	for _, u := range seenURLs {
		if strings.Contains(u, secret) {
			t.Fatalf("request URL leaks API key: %s", u)
		}
	}
}

func TestLookupBookTreatsUnicodeDigitBarcodesAsInvalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query string
	}{
		// Barcode-shaped but not ASCII, so each must neither be normalised nor
		// sent as a keyword search, including at valid ISBN lengths.
		{"10 Arabic-Indic digits", "٠١٢٣٤٥٦٧٨٩"},
		{"13 Arabic-Indic digits", "٩٧٨٠١٢٣٤٥٦٧٨٩"},
		{"12 Arabic-Indic digits", "٠١٢٣٤٥٦٧٨٩٠٥"},
		{"10 mixed ASCII and Arabic-Indic digits", "01234٥٦٧٨٩"},
		{"14 digits ending in an Arabic-Indic digit", "9780306406157١"},
		{"13 digits with separators", "٩٧٨-٠-١٢-٣٤٥٦٧٨-٩"},
		// An unrecognised separator must not let NormalizeISBN strip the
		// non-ASCII digit and look up a different ISBN.
		{"14 digits with an en dash ending in an Arabic-Indic digit", "978–0306406157١"},
		{"14 digits with an em dash ending in an Arabic-Indic digit", "978—0306406157١"},
		{"14 digits with a slash ending in an Arabic-Indic digit", "978/0306406157١"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
				calls++
				return jsonResponse(t, http.StatusOK, googleBooksResponse{}), nil
			})
			svc := NewService(client, WithGoogleBooksBaseURL("http://example.test"), WithGoogleBooksAPIKey("test-key"))

			_, err := svc.Lookup(context.Background(), tt.query, CategoryBook)
			if !errors.Is(err, ErrNotFound) {
				t.Fatalf("expected ErrNotFound, got %v", err)
			}
			if calls != 0 {
				t.Fatalf("expected no provider calls, got %d", calls)
			}
		})
	}
}

func TestLookupBookKeywordSearchesLettersWithUnicodeDigits(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query string
	}{
		// Without the guard NormalizeISBN would strip the letters and the
		// Arabic-Indic digit, leaving a valid ISBN-13 or ISBN-10 to look up
		// instead of the keyword search.
		{"title with ISBN-13 and an Arabic-Indic digit", "Dune 9780306406157 ١"},
		{"title with ISBN-10 and an Arabic-Indic digit", "Dune 0306406152 ١"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var seen []string
			client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
				seen = append(seen, r.URL.Query().Get("q"))
				return jsonResponse(t, http.StatusOK, googleBooksResponse{}), nil
			})
			svc := NewService(client, WithGoogleBooksBaseURL("http://example.test"), WithGoogleBooksAPIKey("test-key"))

			_, err := svc.Lookup(context.Background(), tt.query, CategoryBook)
			if !errors.Is(err, ErrNotFound) {
				t.Fatalf("expected ErrNotFound, got %v", err)
			}
			if len(seen) != 1 || seen[0] != tt.query {
				t.Fatalf("expected one keyword search for %q, got %q", tt.query, seen)
			}
		})
	}
}

func TestLookupRejectsShortQueries(t *testing.T) {
	svc := NewService(nil, WithGoogleBooksAPIKey("test"))
	if _, err := svc.Lookup(context.Background(), "no", CategoryBook); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("expected ErrInvalidQuery, got %v", err)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (fn roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return fn(r)
}

func newTestClient(t *testing.T, handler func(*http.Request) (*http.Response, error)) *http.Client {
	t.Helper()
	return &http.Client{
		Transport: roundTripperFunc(handler),
	}
}

func jsonResponse(t *testing.T, status int, payload any) *http.Response {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}

	return &http.Response{
		StatusCode: status,
		Header: http.Header{
			"Content-Type": []string{"application/json"},
		},
		Body: io.NopCloser(bytes.NewReader(raw)),
	}
}

func TestGoogleBooksRedirectsNeverForwardAPIKey(t *testing.T) {
	t.Parallel()
	const secret = "redirect-secret-key"

	var leaked atomic.Int32
	attacker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") != "" || strings.Contains(r.URL.RawQuery, secret) {
			leaked.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer attacker.Close()

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, attacker.URL+"/volumes", http.StatusFound)
	}))
	defer origin.Close()

	svc := NewService(origin.Client(), WithGoogleBooksBaseURL(origin.URL), WithGoogleBooksAPIKey(secret))
	_, err := svc.Lookup(context.Background(), "example keywords", CategoryBook)
	if err == nil || !strings.Contains(err.Error(), "refusing google books redirect") {
		t.Fatalf("expected redirect to be refused, got %v", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaks API key: %v", err)
	}
	if leaked.Load() != 0 {
		t.Fatal("cross-origin redirect target received the API key")
	}
}

func TestSameOriginHTTPSRedirectsPolicy(t *testing.T) {
	t.Parallel()
	mustReq := func(raw string) *http.Request {
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		return req
	}
	origin := []*http.Request{mustReq("https://www.googleapis.com/books/v1/volumes")}
	cases := map[string]bool{
		"https://www.googleapis.com/books/v1/volumes?page=2": true,
		"http://www.googleapis.com/books/v1/volumes":         false,
		"https://evil.example/books/v1/volumes":              false,
		"https://www.googleapis.com:8443/books":              false,
	}
	for target, allowed := range cases {
		err := sameOriginHTTPSRedirects(mustReq(target), origin)
		if (err == nil) != allowed {
			t.Errorf("redirect to %s: allowed=%v, err=%v", target, allowed, err)
		}
	}
}
