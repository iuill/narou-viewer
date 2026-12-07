package characters

import "strings"

func NormalizeLookupName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// VisibleLookupNames must be used on an already boundary-projected Character.
// It deliberately does not look through name histories or identity events.
func VisibleLookupNames(character Character) []string {
	names := []string{character.CanonicalName}
	if character.FullName != nil {
		names = append(names, *character.FullName)
	}
	return append(names, character.Aliases...)
}
