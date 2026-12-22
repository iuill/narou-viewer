package extraction

import (
	"sort"
	"strings"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
)

func NormalizeSummaryStringList(values []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func GeneratedCharacterIndexByID(values []characters.GeneratedCharacter, characterID string) int {
	characterID = strings.TrimSpace(characterID)
	if characterID == "" {
		return -1
	}
	for index, value := range values {
		if strings.TrimSpace(value.CharacterID) == characterID {
			return index
		}
	}
	return -1
}

func generatedCharactersShareIdentity(left characters.GeneratedCharacter, right characters.GeneratedCharacter) bool {
	leftID := strings.TrimSpace(left.CharacterID)
	rightID := strings.TrimSpace(right.CharacterID)
	if leftID != "" || rightID != "" {
		return leftID != "" && leftID == rightID
	}
	keys := map[string]bool{}
	for _, value := range generatedMergeIdentityKeys(left) {
		keys[value] = true
	}
	for _, value := range generatedMergeIdentityKeys(right) {
		if keys[value] {
			return true
		}
	}
	return false
}

func GeneratedIdentityKeys(value characters.GeneratedCharacter) []string {
	keys := []string{}
	if strings.TrimSpace(value.CharacterID) != "" {
		keys = append(keys, "id:"+strings.TrimSpace(value.CharacterID))
	}
	if strings.TrimSpace(value.CanonicalName) != "" {
		keys = append(keys, strings.TrimSpace(value.CanonicalName))
	}
	if value.FullName != nil && strings.TrimSpace(*value.FullName) != "" {
		keys = append(keys, strings.TrimSpace(*value.FullName))
	}
	for _, fullName := range value.FullNameHistory {
		if strings.TrimSpace(fullName.Text) != "" {
			keys = append(keys, strings.TrimSpace(fullName.Text))
		}
	}
	for _, alias := range value.Aliases {
		if strings.TrimSpace(alias.Text) != "" {
			keys = append(keys, strings.TrimSpace(alias.Text))
		}
	}
	return keys
}

func generatedMergeIdentityKeys(value characters.GeneratedCharacter) []string {
	keys := []string{}
	for _, key := range GeneratedIdentityKeys(value) {
		key = strings.TrimSpace(key)
		if key == "" || strings.HasPrefix(strings.ToLower(key), "id:") || isGenericCharacterAlias(key) {
			continue
		}
		keys = append(keys, key)
	}
	return keys
}

func FilterGeneratedCharacterAliases(value characters.GeneratedCharacter) []characters.GeneratedTextVersion {
	protected := map[string]bool{}
	for _, text := range []string{value.CanonicalName} {
		text = strings.TrimSpace(text)
		if text != "" {
			protected[text] = true
		}
	}
	if value.FullName != nil {
		text := strings.TrimSpace(*value.FullName)
		if text != "" {
			protected[text] = true
		}
	}
	for _, history := range [][]characters.GeneratedTextVersion{value.NameHistory, value.FullNameHistory} {
		for _, item := range history {
			text := strings.TrimSpace(item.Text)
			if text != "" {
				protected[text] = true
			}
		}
	}
	result := []characters.GeneratedTextVersion{}
	for _, alias := range value.Aliases {
		text := strings.TrimSpace(alias.Text)
		if text == "" {
			continue
		}
		if isGenericCharacterAlias(text) && !protected[text] {
			continue
		}
		result = append(result, characters.GeneratedTextVersion{Text: text, EpisodeIndex: alias.EpisodeIndex})
	}
	return NormalizeGeneratedTextVersions(result)
}

func isGenericCharacterAlias(value string) bool {
	switch strings.TrimSpace(value) {
	case "先生", "隊長", "隊長代理", "工房長", "副官",
		"伯母", "伯母さん", "叔母", "叔母さん", "兄", "兄さん", "姉", "姉さん",
		"鍵の人", "白い影", "青い手の少年", "古道具屋の主人",
		"主人", "少年", "少女", "男", "女", "男性", "女性":
		return true
	default:
		return false
	}
}

func MergeGeneratedCharacter(left characters.GeneratedCharacter, right characters.GeneratedCharacter, order episodeorder.Order) characters.GeneratedCharacter {
	result := left
	if strings.TrimSpace(result.CharacterID) == "" {
		result.CharacterID = strings.TrimSpace(right.CharacterID)
	}
	result.NameHistory = MergeGeneratedTextVersionLists(result.NameHistory, right.NameHistory)
	if strings.TrimSpace(right.FirstAppearanceEpisodeIndex) != "" && (order.Compare(right.FirstAppearanceEpisodeIndex, result.FirstAppearanceEpisodeIndex) < 0 || result.FirstAppearanceEpisodeIndex == "") {
		result.FirstAppearanceEpisodeIndex = right.FirstAppearanceEpisodeIndex
	}
	if strings.TrimSpace(result.CanonicalName) != "" && strings.TrimSpace(result.CanonicalEpisodeIndex) != "" {
		result.NameHistory = MergeGeneratedTextVersionLists(result.NameHistory, []characters.GeneratedTextVersion{{Text: result.CanonicalName, EpisodeIndex: result.CanonicalEpisodeIndex}})
	}
	if strings.TrimSpace(right.CanonicalName) != "" && strings.TrimSpace(right.CanonicalEpisodeIndex) != "" {
		result.NameHistory = MergeGeneratedTextVersionLists(result.NameHistory, []characters.GeneratedTextVersion{{Text: right.CanonicalName, EpisodeIndex: right.CanonicalEpisodeIndex}})
	}
	if strings.TrimSpace(right.CanonicalName) != "" && (order.Compare(right.CanonicalEpisodeIndex, result.CanonicalEpisodeIndex) >= 0 || result.CanonicalEpisodeIndex == "") {
		if strings.TrimSpace(result.CanonicalName) != "" && result.CanonicalName != right.CanonicalName {
			result.Aliases = MergeGeneratedTextVersionLists(result.Aliases, []characters.GeneratedTextVersion{{Text: result.CanonicalName, EpisodeIndex: result.CanonicalEpisodeIndex}})
		}
		result.CanonicalName = right.CanonicalName
		result.CanonicalEpisodeIndex = right.CanonicalEpisodeIndex
	}
	result.FullNameHistory = MergeGeneratedTextVersionLists(result.FullNameHistory, GeneratedTextVersionFromPtr(result.FullName, result.FullNameEpisodeIndex), right.FullNameHistory, GeneratedTextVersionFromPtr(right.FullName, right.FullNameEpisodeIndex))
	result.FullName, result.FullNameEpisodeIndex = LatestGeneratedTextVersionValue(result.FullName, result.FullNameEpisodeIndex, result.FullNameHistory, order)
	result.GenderHistory = MergeGeneratedTextVersionLists(result.GenderHistory, GeneratedTextVersionFromPtr(result.Gender, result.GenderEpisodeIndex), right.GenderHistory, GeneratedTextVersionFromPtr(right.Gender, right.GenderEpisodeIndex))
	result.Gender, result.GenderEpisodeIndex = LatestGeneratedTextVersionValue(result.Gender, result.GenderEpisodeIndex, result.GenderHistory, order)
	result.Aliases = MergeGeneratedTextVersionLists(result.Aliases, right.Aliases)
	if strings.TrimSpace(result.CanonicalName) != "" && strings.TrimSpace(result.CanonicalEpisodeIndex) != "" {
		result.Aliases = MergeGeneratedTextVersionLists(result.Aliases, []characters.GeneratedTextVersion{{Text: result.CanonicalName, EpisodeIndex: result.CanonicalEpisodeIndex}})
	}
	result.AppearanceHistory = MergeGeneratedHistoryVersionLists(result.AppearanceHistory, right.AppearanceHistory)
	result.PersonalityHistory = MergeGeneratedHistoryVersionLists(result.PersonalityHistory, right.PersonalityHistory)
	result.SummaryHistory = MergeGeneratedHistoryVersionLists(result.SummaryHistory, right.SummaryHistory)
	result.Aliases = FilterGeneratedCharacterAliases(result)
	return result
}

func GeneratedTextVersionFromPtr(text *string, episodeIndex string) []characters.GeneratedTextVersion {
	if text == nil || strings.TrimSpace(*text) == "" || strings.TrimSpace(episodeIndex) == "" {
		return nil
	}
	return []characters.GeneratedTextVersion{{Text: strings.TrimSpace(*text), EpisodeIndex: strings.TrimSpace(episodeIndex)}}
}

func LatestGeneratedTextVersionValue(current *string, currentEpisodeIndex string, history []characters.GeneratedTextVersion, order episodeorder.Order) (*string, string) {
	latestText := ""
	latestEpisodeIndex := ""
	if current != nil && strings.TrimSpace(*current) != "" && strings.TrimSpace(currentEpisodeIndex) != "" {
		latestText = strings.TrimSpace(*current)
		latestEpisodeIndex = strings.TrimSpace(currentEpisodeIndex)
	}
	for _, value := range history {
		text := strings.TrimSpace(value.Text)
		episodeIndex := strings.TrimSpace(value.EpisodeIndex)
		if text == "" || episodeIndex == "" {
			continue
		}
		if latestEpisodeIndex == "" || order.Compare(episodeIndex, latestEpisodeIndex) >= 0 {
			latestText = text
			latestEpisodeIndex = episodeIndex
		}
	}
	if latestText == "" || latestEpisodeIndex == "" {
		return nil, ""
	}
	return &latestText, latestEpisodeIndex
}

func MergeGeneratedTextVersionLists(lists ...[]characters.GeneratedTextVersion) []characters.GeneratedTextVersion {
	values := []characters.GeneratedTextVersion{}
	for _, list := range lists {
		values = append(values, list...)
	}
	return NormalizeGeneratedTextVersions(values)
}

func MergeGeneratedHistoryVersionLists(lists ...[]characters.GeneratedHistoryVersion) []characters.GeneratedHistoryVersion {
	values := []characters.GeneratedHistoryVersion{}
	for _, list := range lists {
		values = append(values, list...)
	}
	return NormalizeGeneratedHistoryVersions(values)
}

func SortGeneratedCharacters(values []characters.GeneratedCharacter) {
	sort.SliceStable(values, func(i, j int) bool {
		diff := CompareEpisodeString(values[i].FirstAppearanceEpisodeIndex, values[j].FirstAppearanceEpisodeIndex)
		if diff != 0 {
			return diff < 0
		}
		return values[i].CanonicalName < values[j].CanonicalName
	})
}

func isDigitsString(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func MaxInt(left int, right int) int {
	if left > right {
		return left
	}
	return right
}

func CompareEpisodeString(left string, right string) int {
	return episodeorder.Numeric(left, right)
}
