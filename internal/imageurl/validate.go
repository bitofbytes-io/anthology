// Package imageurl validates images supplied by users.
package imageurl

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
)

const maxURLLength = 4096

// allowedImageMIMETypes lists permitted MIME types for data URI images.
var allowedImageMIMETypes = map[string]bool{
	"image/jpeg":    true,
	"image/png":     true,
	"image/gif":     true,
	"image/webp":    true,
	"image/svg+xml": true,
}

// Validate checks an HTTPS URL or an inline image, including decoded size.
func Validate(raw, field string, limit int) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}

	if strings.HasPrefix(trimmed, "data:") {
		parts := strings.SplitN(trimmed, ",", 2)
		if len(parts) != 2 {
			return "", fmt.Errorf("%s data URI is invalid", field)
		}

		// Extract and validate MIME type from the data URI header (e.g., "data:image/png;base64")
		header := parts[0]
		mimeType := strings.TrimPrefix(header, "data:")
		mimeType = strings.TrimSuffix(mimeType, ";base64")
		mimeType = strings.ToLower(mimeType)
		if !allowedImageMIMETypes[mimeType] {
			return "", fmt.Errorf("%s must be a valid image type (JPEG, PNG, GIF, WebP, or SVG)", field)
		}

		decoded, err := base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			return "", fmt.Errorf("%s must contain valid base64 image data", field)
		}

		if len(decoded) > limit {
			return "", fmt.Errorf("%s must be at most %d bytes", field, limit)
		}

		return trimmed, nil
	}

	if len(trimmed) > maxURLLength {
		return "", fmt.Errorf("%s must be shorter than %d characters", field, maxURLLength)
	}

	// Validate external URL: must be valid URL with https scheme
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%s must be a valid URL", field)
	}
	if parsed.Scheme != "https" {
		return "", fmt.Errorf("%s URL must use HTTPS", field)
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("%s URL must have a valid host", field)
	}

	return trimmed, nil
}
