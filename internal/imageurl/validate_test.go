package imageurl

import (
	"encoding/base64"
	"testing"
)

func TestDecodedSizeIncludesOnlyUnpaddedBytes(t *testing.T) {
	for _, size := range []int{7, 8, 9} {
		input := "data:image/png;base64," + base64.StdEncoding.EncodeToString(make([]byte, size))
		if _, err := Validate(input, "image", 8); (err != nil) != (size > 8) {
			t.Errorf("%d decoded bytes: %v", size, err)
		}
	}
}
