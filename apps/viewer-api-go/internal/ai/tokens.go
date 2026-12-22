package ai

import "strings"

func EstimateTokenCount(value string) int {
	trimmed := strings.TrimSpace(value)
	runes := len([]rune(trimmed))
	if runes == 0 {
		return 0
	}
	return max(runes, (len(trimmed)+3)/4)
}
