package items

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestServiceRejectsUnknownItemType(t *testing.T) {
	ctx := context.Background()
	repo, owner := newTestRepository(t)
	svc := NewService(repo)

	_, err := svc.Create(ctx, CreateItemInput{OwnerID: owner, Title: "Mystery", ItemType: ItemType("comic")})
	var validation *ValidationError
	if !errors.As(err, &validation) || !strings.Contains(err.Error(), "itemType must be one of") {
		t.Fatalf("expected itemType validation error on create, got %v", err)
	}

	item, err := svc.Create(ctx, CreateItemInput{OwnerID: owner, Title: "Known", ItemType: ItemTypeBook})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	_, err = svc.Update(ctx, item.ID, owner, patchOf(t, map[string]any{"itemType": "Book"}))
	if !errors.As(err, &validation) || !strings.Contains(err.Error(), "itemType must be one of") {
		t.Fatalf("expected itemType validation error on update, got %v", err)
	}
	stored, err := svc.Get(ctx, item.ID, owner)
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if stored.ItemType != ItemTypeBook {
		t.Fatalf("expected item type to remain book, got %q", stored.ItemType)
	}
}

func TestServiceConvertingBookRemovesISBNLookup(t *testing.T) {
	ctx := t.Context()
	repo, owner := newTestRepository(t)
	svc := NewService(repo)
	const isbn = "9780306406157"
	book, err := svc.Create(ctx, CreateItemInput{OwnerID: owner, Title: "Was A Book", ItemType: ItemTypeBook, ISBN13: isbn})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}
	if found, err := repo.FindByISBN(ctx, isbn, owner); err != nil || found.ID != book.ID {
		t.Fatalf("lookup before conversion: got %v, %v, want %v", found.ID, err, book.ID)
	}
	if _, err := svc.Update(ctx, book.ID, owner, patchOf(t, map[string]any{"itemType": ItemTypeGame})); err != nil {
		t.Fatalf("update to game: %v", err)
	}
	if _, err := repo.FindByISBN(ctx, isbn, owner); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected former ISBN not to match the converted item, got %v", err)
	}
}

func TestServiceRejectsOversizedCoverImage(t *testing.T) {
	repo, owner := newTestRepository(t)
	svc := NewService(repo)

	bigPayload := makeDataURICoverBytes(maxCoverImageBytes + 1)
	_, err := svc.Create(context.Background(), CreateItemInput{OwnerID: owner, Title: "Big Cover", ItemType: ItemTypeBook, CoverImage: bigPayload})
	if err == nil {
		t.Fatalf("expected oversized cover image to be rejected")
	}

	item, err := svc.Create(context.Background(), CreateItemInput{OwnerID: owner, Title: "Small cover", ItemType: ItemTypeBook, CoverImage: "data:image/png;base64,aA=="})
	if err != nil {
		t.Fatalf("create with small cover: %v", err)
	}
	_, err = svc.Update(context.Background(), item.ID, owner, patchOf(t, map[string]any{"coverImage": bigPayload}))
	if err == nil {
		t.Fatalf("expected oversized cover image to be rejected on update")
	}
}

func TestServiceRejectsNonImageDataURI(t *testing.T) {
	svc := NewService(nil)
	owner := uuid.New()

	// Attempt to use a non-image MIME type (e.g., text/html for XSS)
	htmlPayload := "data:text/html;base64," + base64.StdEncoding.EncodeToString([]byte("<script>alert(1)</script>"))
	_, err := svc.Create(context.Background(), CreateItemInput{OwnerID: owner, Title: "XSS Attempt", ItemType: ItemTypeBook, CoverImage: htmlPayload})
	if err == nil {
		t.Fatalf("expected non-image data URI to be rejected")
	}
	if !strings.Contains(err.Error(), "valid image type") {
		t.Fatalf("expected error about image type, got: %v", err)
	}

	// Attempt with application/javascript
	jsPayload := "data:application/javascript;base64," + base64.StdEncoding.EncodeToString([]byte("alert(1)"))
	_, err = svc.Create(context.Background(), CreateItemInput{OwnerID: owner, Title: "JS Attempt", ItemType: ItemTypeBook, CoverImage: jsPayload})
	if err == nil {
		t.Fatalf("expected non-image data URI to be rejected")
	}
}

func TestServiceAllowsDataURIsLongerThanURLLimitWhenUnderByteCap(t *testing.T) {
	repo, owner := newTestRepository(t)
	svc := NewService(repo)

	payload := makeDataURICoverBytes(maxCoverImageBytes)
	item, err := svc.Create(context.Background(), CreateItemInput{
		OwnerID:    owner,
		Title:      "Large data URI",
		ItemType:   ItemTypeBook,
		CoverImage: payload,
	})
	if err != nil {
		t.Fatalf("expected data URI under byte cap to be accepted, got error: %v", err)
	}
	if item.CoverImage != payload {
		t.Fatalf("expected cover image to be stored, got %q", item.CoverImage)
	}

	updatePayload := makeDataURICoverBytes(4200)
	updated, err := svc.Update(context.Background(), item.ID, owner, patchOf(t, map[string]any{"coverImage": updatePayload}))
	if err != nil {
		t.Fatalf("expected update to accept long data URI, got error: %v", err)
	}
	if updated.CoverImage != updatePayload {
		t.Fatalf("expected cover image to be updated, got %q", updated.CoverImage)
	}
}

func makeDataURICoverBytes(byteCount int) string {
	data := bytes.Repeat([]byte{0x42}, byteCount)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}
