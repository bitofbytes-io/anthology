package http

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"log/slog"

	"anthology/internal/items"
)

func TestSeriesHandlerUpdateRejectsEmptyNewName(t *testing.T) {
	service := items.NewService(nil)
	handler := NewSeriesHandler(service, slog.New(slog.NewTextHandler(io.Discard, nil)))

	req := httptest.NewRequest(http.MethodPut, "/api/series?name=Old", strings.NewReader(`{"newName":"   "}`))
	req = reqWithUser(req)
	rec := httptest.NewRecorder()

	handler.Update(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}

	var response map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if response["error"] != "new series name is required" {
		t.Fatalf("expected validation error, got %v", response["error"])
	}
}

func TestSeriesHandlerUpdateRejectsOversizedBody(t *testing.T) {
	service := items.NewService(nil)
	handler := NewSeriesHandler(service, slog.New(slog.NewTextHandler(io.Discard, nil)))

	hugeName := strings.Repeat("a", int(maxJSONBodyBytes))
	body := `{"newName":"` + hugeName + `"}`

	req := httptest.NewRequest(http.MethodPut, "/api/series?name=Old", strings.NewReader(body))
	req = reqWithUser(req)
	rec := httptest.NewRecorder()

	handler.Update(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status 413, got %d", rec.Code)
	}
}

func TestSeriesUpdateInvalidNumbering(t *testing.T) {
	handler := NewSeriesHandler(items.NewService(nil), slog.Default())
	for _, raw := range []string{
		`{"totalVolumes":5,"books":[]}`,
		`{"totalVolumes":201,"books":[{}]}`,
		`{"totalVolumes":2,"books":[{"id":"00000000-0000-0000-0000-000000000001","volumeNumber":3,"updatedAt":"2025-01-01T00:00:00Z"}]}`,
		`{"totalVolumes":null,"books":[{"id":"00000000-0000-0000-0000-000000000001","volumeNumber":0,"updatedAt":"2025-01-01T00:00:00Z"}]}`,
		`{"totalVolumes":null,"books":[{"volumeNumber":1.5}]}`,
		`{"totalVolumes":2,"books":[{"id":"00000000-0000-0000-0000-000000000001","updatedAt":"2025-01-01T00:00:00Z"}]}`,
	} {
		req := httptest.NewRequest(http.MethodPut, "/api/series/detail?name=Old", strings.NewReader(`{"newName":"New","volumes":`+raw+`}`))
		rec := httptest.NewRecorder()
		handler.Update(rec, reqWithUser(req))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: got %d", raw, rec.Code)
		}
	}
}

func TestDecodeSeriesUpdateExplicitNulls(t *testing.T) {
	raw := `{"newName":"New","volumes":{"totalVolumes":null,"books":[
        {"id":"00000000-0000-0000-0000-000000000001","volumeNumber":null,"updatedAt":"2025-01-01T00:00:00Z"},
        {"id":"00000000-0000-0000-0000-000000000002","volumeNumber":2,"updatedAt":"2025-01-01T00:00:00Z"}
    ]}}`
	req := httptest.NewRequest(http.MethodPut, "/api/series/detail?name=Old", strings.NewReader(raw))
	update, err := decodeSeriesUpdate(httptest.NewRecorder(), req)
	if err != nil {
		t.Fatal(err)
	}
	v := update.Volumes
	if update.NewName != "New" || v == nil || v.PreserveTotals || v.TotalVolumes != nil || len(v.Books) != 2 || v.Books[0].VolumeNumber != nil || v.Books[1].VolumeNumber == nil || *v.Books[1].VolumeNumber != 2 {
		t.Fatalf("unexpected update: %+v", update)
	}
	raw = strings.Replace(raw, `"totalVolumes":null,`, "", 1)
	req = httptest.NewRequest(http.MethodPut, "/api/series/detail?name=Old", strings.NewReader(raw))
	update, err = decodeSeriesUpdate(httptest.NewRecorder(), req)
	if err != nil || update.Volumes == nil || !update.Volumes.PreserveTotals {
		t.Fatalf("omitted total must preserve per-book totals: %+v %v", update, err)
	}
}
