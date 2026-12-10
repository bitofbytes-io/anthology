package catalog

import "strings"

// ISBNMatchKey keeps the ASCII digits and any X check digit of an ISBN,
// uppercased, so ISBN-10s ending in X compare correctly. The Postgres
// repository mirrors this by stripping [^0-9Xx] with regexp_replace and
// applying upper().
func ISBNMatchKey(value string) string {
	var builder strings.Builder
	for _, r := range value {
		switch {
		case r >= '0' && r <= '9':
			builder.WriteRune(r)
		case r == 'x' || r == 'X':
			builder.WriteByte('X')
		}
	}
	return builder.String()
}

// NormalizeISBN returns the match key for a scanned ISBN, or "" unless it has
// the shape of an ISBN-13 (13 digits) or ISBN-10 (9 digits plus a digit or X).
func NormalizeISBN(value string) string {
	key := ISBNMatchKey(value)
	switch {
	case len(key) == 13 && !strings.Contains(key, "X"):
		return key
	case len(key) == 10 && !strings.Contains(key[:9], "X"):
		return key
	default:
		return ""
	}
}
