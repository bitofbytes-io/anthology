package shelves

import (
	"anthology/internal/imageurl"
	"fmt"
)

const maxPhotoURLBytes = 5 * 1024 * 1024

func sanitizePhotoURL(raw string) (string, error) {
	value, err := imageurl.Validate(raw, "photoUrl", maxPhotoURLBytes)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrValidation, err)
	}
	return value, nil
}
