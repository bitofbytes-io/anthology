package items

import (
	"slices"
	"testing"
)

func TestServiceFindDuplicates(t *testing.T) {
	repo, owner := newTestRepository(t)
	svc := NewService(repo)
	book, err := svc.Create(t.Context(), CreateItemInput{
		OwnerID:    owner,
		Title:      "Clean Code",
		ItemType:   ItemTypeBook,
		ISBN13:     "978-0132350884",
		ISBN10:     "0132350882",
		CoverImage: "https://example.com/cover.jpg",
	})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}
	match := []DuplicateMatch{{
		ID:                book.ID,
		Title:             "Clean Code",
		PrimaryIdentifier: "978-0132350884",
		IdentifierType:    "ISBN-13",
		CoverURL:          "https://example.com/cover.jpg",
		UpdatedAt:         book.UpdatedAt,
	}}

	for _, tc := range []struct {
		name  string
		input DuplicateCheckInput
		want  []DuplicateMatch
	}{
		{"normalized title", DuplicateCheckInput{Title: "  ClEaN CoDe "}, match},
		{"partial title", DuplicateCheckInput{Title: "Code"}, nil},
		{"different title", DuplicateCheckInput{Title: "The Old Man and the Sea"}, nil},
		{"exact isbn13", DuplicateCheckInput{ISBN13: "978-0132350884"}, match},
		{"isbn13 without hyphens", DuplicateCheckInput{ISBN13: "9780132350884"}, match},
		{"isbn13 with spaces", DuplicateCheckInput{ISBN13: "978 0132350884"}, match},
		{"exact isbn10", DuplicateCheckInput{ISBN10: "0132350882"}, match},
		{"isbn10 with hyphen", DuplicateCheckInput{ISBN10: "0-132350882"}, match},
		{"different isbn13", DuplicateCheckInput{ISBN13: "9780321125217"}, nil},
		{"different isbn10", DuplicateCheckInput{ISBN10: "0321125215"}, nil},
		{"empty input", DuplicateCheckInput{}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := svc.FindDuplicates(t.Context(), tc.input, owner)
			if err != nil {
				t.Fatalf("find duplicates: %v", err)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matches = %+v, want %+v", got, tc.want)
			}
		})
	}
}
