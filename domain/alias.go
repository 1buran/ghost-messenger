package domain

import (
	"errors"
	"fmt"
	"strings"
)

const aliasReservedPrefix = "ghost-" // reserved for internal placeholder aliases

// ValidateAlias reports whether name is a valid contact alias: at least
// 5 characters and not starting with the reserved "ghost-" prefix.
func ValidateAlias(name string) error {
	if len(name) < 5 {
		return errors.New("alias must contains at least 5 characters")
	}

	if strings.HasPrefix(name, aliasReservedPrefix) {
		return fmt.Errorf("alias started from %q is not allowed", aliasReservedPrefix)
	}
	return nil
}
