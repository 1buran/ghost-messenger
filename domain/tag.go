package domain

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const tagMaxLength = 32

// NormalizeTag sanitizes a contact tag with the strict HTML policy, trims it
// and validates that it is 1..32 characters with no control characters.
func NormalizeTag(raw string) (string, error) {
	tag := strings.TrimSpace(Policy.Sanitize(raw))

	switch {
	case tag == "":
		return "", errors.New("tag is required")
	case utf8.RuneCountInString(tag) > tagMaxLength:
		return "", fmt.Errorf("tag must be at most %d characters", tagMaxLength)
	}

	for _, r := range tag {
		if unicode.IsControl(r) {
			return "", errors.New("tag contains control characters")
		}
	}

	return tag, nil
}
