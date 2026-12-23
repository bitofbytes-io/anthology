package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"anthology/internal/config"
	"anthology/internal/importer"
	"anthology/internal/metrics"
)

func scrapeMetrics(t *testing.T, m *metrics.Metrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	metrics.NewMux(m.Handler()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics status = %d, want %d", rec.Code, http.StatusOK)
	}
	return rec.Body.String()
}

func TestRouterRecordsREDMetricsByRoutePattern(t *testing.T) {
	m := metrics.New()
	router := NewRouter(
		config.Config{Environment: "development"},
		nil, nil, nil, nil, nil, nil,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		m,
	)

	const itemID = "3d4c1f0e-6a55-4d5e-9a3b-1c2d3e4f5a6b"
	// Without a session cookie the auth middleware rejects protected routes
	// before their subrouters run; they must still be labelled by pattern.
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/api/items/"+itemID, nil),
		httptest.NewRequest(http.MethodGet, "/api/items/"+itemID+"?q=private", nil),
		httptest.NewRequest(http.MethodGet, "/api/series/detail?name=private", nil),
		httptest.NewRequest(http.MethodGet, "/api/unknown/"+itemID, nil),
		httptest.NewRequest(http.MethodGet, "/health", nil),
		httptest.NewRequest(http.MethodGet, "/api/health", nil),
	} {
		router.ServeHTTP(httptest.NewRecorder(), req)
	}

	// The public router must not serve metrics.
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("public GET /metrics status = %d, want %d", rec.Code, http.StatusNotFound)
	}

	body := scrapeMetrics(t, m)
	for _, want := range []string{
		`http_requests_total{method="GET",route="/api/items/{id}",status="401"} 2`,
		`http_requests_total{method="GET",route="/api/series/detail",status="401"} 1`,
		`http_requests_total{method="GET",route="unmatched",status="404"} 1`,
		`http_request_duration_seconds_count{method="GET",route="/api/items/{id}",status="401"} 2`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output missing %q", want)
		}
	}
	for _, unwanted := range []string{itemID, "private", "/health", "/metrics"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("metrics output contains %q", unwanted)
		}
	}
}

// Both response writer wrappers must let the upload extend the connection's write deadline.
func TestCSVImportOutlivesServerWriteTimeoutThroughMetricsMiddleware(t *testing.T) {
	for _, path := range []string{csvImportPath, csvImportPreviewPath} {
		t.Run(path, func(t *testing.T) {
			m := metrics.New()
			logger := newTestLogger()
			lookup := slowCatalogStub{delay: 300 * time.Millisecond}
			handler := NewItemHandler(nil, nil, importer.NewCSVImporter(&csvStoreStub{}, lookup), logger)
			handler.metrics = m

			r := chi.NewRouter()
			r.Use(m.Middleware(r))
			r.Use(newSlogMiddleware(logger))
			r.Post(csvImportPath, func(w http.ResponseWriter, r *http.Request) {
				handler.ImportCSV(w, reqWithUser(r))
			})
			r.Post(csvImportPreviewPath, func(w http.ResponseWriter, r *http.Request) {
				handler.PreviewCSVImport(w, reqWithUser(r))
			})
			srv := httptest.NewUnstartedServer(r)
			srv.Config.WriteTimeout = 100 * time.Millisecond
			srv.Start()
			defer srv.Close()

			upload := newMultipartCSVRequest(t, strings.Join([]string{
				"title,creator,itemType,releaseYear,pageCount,isbn13,isbn10,description,coverImage,notes",
				",,book,,,9780000000001,,,,",
			}, "\n"))
			resp, err := srv.Client().Post(srv.URL+path, upload.Header.Get("Content-Type"), upload.Body)
			if err != nil {
				t.Fatalf("response lost after server WriteTimeout: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("expected status 200, got %d", resp.StatusCode)
			}
			if path == csvImportPreviewPath {
				var preview importer.Preview
				if err := json.NewDecoder(resp.Body).Decode(&preview); err != nil {
					t.Fatalf("decode preview: %v", err)
				}
				if len(preview.Rows) != 1 || len(preview.Rows[0].Candidates) != 1 {
					t.Fatalf("expected one candidate, got %+v", preview)
				}
			} else {
				var summary importer.Summary
				if err := json.NewDecoder(resp.Body).Decode(&summary); err != nil {
					t.Fatalf("decode summary: %v", err)
				}
				if summary.Imported != 1 {
					t.Fatalf("expected one imported row, got %+v", summary)
				}
			}

			body := scrapeMetrics(t, m)
			for _, want := range []string{
				`http_requests_total{method="POST",route="` + path + `",status="200"} 1`,
				`anthology_uploads_total{result="success"} 1`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("metrics output missing %q", want)
				}
			}
		})
	}
}

func TestCSVUploadsAreCountedByResult(t *testing.T) {
	m := metrics.New()
	handler := NewItemHandler(nil, nil, importer.NewCSVImporter(&csvStoreStub{}, nil), slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler.metrics = m

	handler.ImportCSV(httptest.NewRecorder(), reqWithUser(newMultipartCSVRequest(t, strings.Join([]string{
		"title,creator,itemType,releaseYear,pageCount,isbn13,isbn10,description,coverImage,notes",
		"Title A,Creator,book,2020,300,9780000000001,0000000001,Desc,,Notes",
	}, "\n"))))
	handler.PreviewCSVImport(httptest.NewRecorder(), reqWithUser(newMultipartCSVRequest(t, "title,itemType\nbad,csv\n")))

	var missingFile bytes.Buffer
	writer := multipart.NewWriter(&missingFile)
	_ = writer.WriteField("other", "value")
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, csvImportPath, &missingFile)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	handler.ImportCSV(httptest.NewRecorder(), reqWithUser(req))

	body := scrapeMetrics(t, m)
	for _, want := range []string{
		`anthology_uploads_total{result="success"} 1`,
		`anthology_uploads_total{result="invalid"} 2`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output missing %q", want)
		}
	}
}

func TestCSVUploadErrors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handle  func(*ItemHandler, http.ResponseWriter, *http.Request)
		wantErr string
		wantLog string
	}{
		{"import", (*ItemHandler).ImportCSV, "bulk import failed", "csv import failed"},
		{"preview", (*ItemHandler).PreviewCSVImport, "import preview failed", "csv import preview failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			store := &csvStoreStub{listErr: errors.New("store unavailable")}
			logger := slog.New(slog.NewTextHandler(&logs, nil))
			handler := NewItemHandler(nil, nil, importer.NewCSVImporter(store, nil), logger)

			checkError := func(csv string, status int, message, result string) {
				t.Helper()
				handler.metrics = metrics.New()
				rec := httptest.NewRecorder()
				tc.handle(handler, rec, reqWithUser(newMultipartCSVRequest(t, csv)))
				var response map[string]string
				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode error response: %v", err)
				}
				if rec.Code != status || response["error"] != message {
					t.Errorf("got %d %s, want %d with error %q", rec.Code, rec.Body, status, message)
				}
				want := `anthology_uploads_total{result="` + result + `"} 1`
				if !strings.Contains(scrapeMetrics(t, handler.metrics), want+"\n") {
					t.Errorf("metrics output missing %q", want)
				}
			}
			checkError("", http.StatusBadRequest, "invalid csv upload: file is empty", metrics.UploadInvalid)
			checkError(validPreviewCSV, http.StatusInternalServerError, tc.wantErr, metrics.UploadError)

			if !strings.Contains(logs.String(), `msg="`+tc.wantLog+`"`) {
				t.Errorf("missing failure log %q in %s", tc.wantLog, logs.String())
			}
		})
	}
}
