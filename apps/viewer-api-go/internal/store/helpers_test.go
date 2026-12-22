package store

import (
	"strings"
)

func normalizeLabelPtr(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func stringPtrOrNil(value *string) *string {
	if value == nil {
		return nil
	}
	return value
}
