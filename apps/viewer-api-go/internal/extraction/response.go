package extraction

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func NormalizeOpenRouterResponse(raw []byte, novelID string, fallbackEpisodeIndex string) (Delta, error) {
	var payload struct {
		ProcessedUpToEpisodeIndex string              `json:"processedUpToEpisodeIndex"`
		NewCharacters             []json.RawMessage   `json:"newCharacters"`
		CharacterUpdates          []json.RawMessage   `json:"characterUpdates"`
		MergeProposals            []MergeProposal     `json:"mergeProposals"`
		UnresolvedMentions        []UnresolvedMention `json:"unresolvedMentions"`
		Terms                     json.RawMessage     `json:"terms"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return Delta{}, errors.New("OpenRouter response was not valid JSON.")
	}
	if payload.NewCharacters == nil || payload.CharacterUpdates == nil || payload.MergeProposals == nil || payload.UnresolvedMentions == nil {
		return Delta{}, errors.New("OpenRouter response did not match the expected extraction schema.")
	}
	if payload.Terms == nil || string(payload.Terms) == "null" {
		return Delta{}, errors.New("OpenRouter response did not match the expected extraction schema: terms is required.")
	}
	var rawTerms []json.RawMessage
	if err := json.Unmarshal(payload.Terms, &rawTerms); err != nil {
		return Delta{}, errors.New("OpenRouter response did not match the expected extraction schema: terms must be an array.")
	}
	if !isDigitsString(payload.ProcessedUpToEpisodeIndex) {
		payload.ProcessedUpToEpisodeIndex = fallbackEpisodeIndex
	}
	delta := Delta{
		MergeProposals:     normalizeMergeProposals(payload.MergeProposals),
		UnresolvedMentions: NormalizeUnresolvedMentions(payload.UnresolvedMentions, payload.ProcessedUpToEpisodeIndex, fallbackEpisodeIndex),
	}
	for _, rawTerm := range rawTerms {
		term, keep, err := normalizeOpenRouterTerm(rawTerm, payload.ProcessedUpToEpisodeIndex, fallbackEpisodeIndex)
		if err != nil {
			return Delta{}, err
		}
		if keep {
			delta.Terms = append(delta.Terms, term)
		}
	}
	delta.Terms = terms.CombineTermFacts(delta.Terms)
	for _, rawItem := range payload.NewCharacters {
		character, ok := normalizeOpenRouterCharacter(rawItem, payload.ProcessedUpToEpisodeIndex, fallbackEpisodeIndex)
		if !ok {
			return Delta{}, errors.New("OpenRouter response did not match the expected extraction character schema.")
		}
		delta.NewCharacters = append(delta.NewCharacters, character)
	}
	for _, rawItem := range payload.CharacterUpdates {
		character, ok := normalizeOpenRouterCharacter(rawItem, payload.ProcessedUpToEpisodeIndex, fallbackEpisodeIndex)
		if !ok || strings.TrimSpace(character.CharacterID) == "" {
			return Delta{}, errors.New("OpenRouter response did not match the expected extraction character update schema.")
		}
		// Existing persisted data is the authority for first appearance. An
		// update response must never move a character into an earlier boundary.
		character.FirstAppearanceEpisodeIndex = ""
		delta.CharacterUpdates = append(delta.CharacterUpdates, character)
	}
	SortGeneratedCharacters(delta.NewCharacters)
	SortGeneratedCharacters(delta.CharacterUpdates)
	return delta, nil
}

func NormalizeOpenRouterResponseForEpisodes(raw []byte, novelID string, fallbackEpisodeIndex string, allowedEpisodeIndexes []string) (Delta, error) {
	if err := validateOpenRouterTermContract(raw); err != nil {
		return Delta{}, err
	}
	delta, err := NormalizeOpenRouterResponse(raw, novelID, fallbackEpisodeIndex)
	if err != nil {
		return Delta{}, err
	}
	if err := ValidateDeltaEpisodeIndexes(delta, allowedEpisodeIndexes); err != nil {
		return Delta{}, err
	}
	return delta, nil
}

func validateOpenRouterTermContract(raw []byte) error {
	var payload struct {
		Terms json.RawMessage `json:"terms"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.Terms == nil || string(payload.Terms) == "null" {
		return extractionTermContractError()
	}
	var rawTerms []json.RawMessage
	if err := json.Unmarshal(payload.Terms, &rawTerms); err != nil {
		return extractionTermContractError()
	}
	for _, rawTerm := range rawTerms {
		var item map[string]json.RawMessage
		if err := json.Unmarshal(rawTerm, &item); err != nil || len(item) != 4 {
			return extractionTermContractError()
		}
		for _, key := range []string{"term", "reading", "category", "descriptionHistory"} {
			if item[key] == nil {
				return extractionTermContractError()
			}
		}
		var termText string
		if err := json.Unmarshal(item["term"], &termText); err != nil || strings.TrimSpace(termText) == "" {
			return extractionTermContractError()
		}
		if string(item["reading"]) != "null" {
			if err := validateOpenRouterTermVersion(item["reading"], "text", false); err != nil {
				return err
			}
		}
		if err := validateOpenRouterTermVersion(item["category"], "value", true); err != nil {
			return err
		}
		var descriptions []json.RawMessage
		if err := json.Unmarshal(item["descriptionHistory"], &descriptions); err != nil || len(descriptions) == 0 {
			return extractionTermContractError()
		}
		for _, description := range descriptions {
			if err := validateOpenRouterTermVersion(description, "text", false); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateOpenRouterTermVersion(raw json.RawMessage, valueKey string, category bool) error {
	var item map[string]json.RawMessage
	if err := json.Unmarshal(raw, &item); err != nil || len(item) != 2 || item[valueKey] == nil || item["episodeIndex"] == nil || isJSONNull(item[valueKey]) || isJSONNull(item["episodeIndex"]) {
		return extractionTermContractError()
	}
	var value string
	var episodeIndex string
	if json.Unmarshal(item[valueKey], &value) != nil || strings.TrimSpace(value) == "" || json.Unmarshal(item["episodeIndex"], &episodeIndex) != nil || !isDigitsString(episodeIndex) {
		return extractionTermContractError()
	}
	if category {
		switch value {
		case string(terms.CategoryOrganization), string(terms.CategoryPlace), string(terms.CategoryItem), string(terms.CategorySkill), string(terms.CategoryRace), string(terms.CategoryEvent), string(terms.CategoryOther):
		default:
			return extractionTermContractError()
		}
	}
	return nil
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func ValidateDeltaEpisodeIndexes(delta Delta, allowedEpisodeIndexes []string) error {
	allowed := map[string]bool{}
	for _, episodeIndex := range allowedEpisodeIndexes {
		episodeIndex = strings.TrimSpace(episodeIndex)
		if episodeIndex != "" {
			allowed[episodeIndex] = true
		}
	}
	if len(allowed) == 0 {
		return nil
	}
	invalidEpisodeIndex := ""
	validate := func(episodeIndex string) bool {
		episodeIndex = strings.TrimSpace(episodeIndex)
		valid := episodeIndex == "" || allowed[episodeIndex]
		if !valid && invalidEpisodeIndex == "" {
			invalidEpisodeIndex = episodeIndex
		}
		return valid
	}
	validateTextVersions := func(values []characters.GeneratedTextVersion) bool {
		for _, value := range values {
			if !validate(value.EpisodeIndex) {
				return false
			}
		}
		return true
	}
	validateHistoryVersions := func(values []characters.GeneratedHistoryVersion) bool {
		for _, value := range values {
			if !validate(value.EpisodeIndex) {
				return false
			}
		}
		return true
	}
	validateCharacter := func(character characters.GeneratedCharacter) bool {
		if !validate(character.CanonicalEpisodeIndex) || !validate(character.FirstAppearanceEpisodeIndex) ||
			!validate(character.FullNameEpisodeIndex) || !validate(character.GenderEpisodeIndex) {
			return false
		}
		for _, values := range [][]characters.GeneratedTextVersion{
			character.NameHistory,
			character.FullNameHistory,
			character.GenderHistory,
			character.Aliases,
		} {
			if !validateTextVersions(values) {
				return false
			}
		}
		for _, values := range [][]characters.GeneratedHistoryVersion{
			character.AppearanceHistory,
			character.PersonalityHistory,
			character.SummaryHistory,
		} {
			if !validateHistoryVersions(values) {
				return false
			}
		}
		return true
	}
	for _, character := range delta.NewCharacters {
		if !validateCharacter(character) {
			return extractionEpisodeBoundaryError(invalidEpisodeIndex)
		}
	}
	for _, character := range delta.CharacterUpdates {
		if !validateCharacter(character) {
			return extractionEpisodeBoundaryError(invalidEpisodeIndex)
		}
	}
	for _, mention := range delta.UnresolvedMentions {
		if !validate(mention.EpisodeIndex) {
			return extractionEpisodeBoundaryError(invalidEpisodeIndex)
		}
	}
	for _, term := range delta.Terms {
		for _, value := range term.ReadingHistory {
			if !validate(value.EpisodeIndex) {
				return extractionEpisodeBoundaryError(invalidEpisodeIndex)
			}
		}
		for _, value := range term.CategoryHistory {
			if !validate(value.EpisodeIndex) {
				return extractionEpisodeBoundaryError(invalidEpisodeIndex)
			}
		}
		for _, value := range term.DescriptionHistory {
			if !validate(value.EpisodeIndex) {
				return extractionEpisodeBoundaryError(invalidEpisodeIndex)
			}
		}
	}
	return nil
}

func extractionEpisodeBoundaryError(episodeIndex string) error {
	return fmt.Errorf("OpenRouter response contained episodeIndex %q outside the current extraction batch.", strings.TrimSpace(episodeIndex))
}

func normalizeOpenRouterTerm(raw json.RawMessage, episodeIndexes ...string) (terms.GeneratedTerm, bool, error) {
	var item map[string]json.RawMessage
	if err := json.Unmarshal(raw, &item); err != nil {
		return terms.GeneratedTerm{}, false, extractionTermContractError()
	}
	for _, key := range []string{"term", "reading", "category", "descriptionHistory"} {
		if _, ok := item[key]; !ok {
			return terms.GeneratedTerm{}, false, extractionTermContractError()
		}
	}
	var termText string
	if err := json.Unmarshal(item["term"], &termText); err != nil {
		return terms.GeneratedTerm{}, false, extractionTermContractError()
	}
	termText = strings.TrimSpace(termText)
	readingHistory := []terms.TextVersion{}
	if string(item["reading"]) != "null" {
		value, err := decodeTermVersionObject(item["reading"], "text", episodeIndexes...)
		if err != nil {
			return terms.GeneratedTerm{}, false, err
		}
		if strings.TrimSpace(value["text"]) != "" {
			readingHistory = append(readingHistory, terms.TextVersion{Text: strings.TrimSpace(value["text"]), EpisodeIndex: value["episodeIndex"]})
		}
	}
	categoryValue, err := decodeTermVersionObject(item["category"], "value", episodeIndexes...)
	if err != nil {
		return terms.GeneratedTerm{}, false, err
	}
	categoryHistory := []terms.CategoryVersion{{
		Category:     terms.NormalizeCategory(strings.TrimSpace(categoryValue["value"])),
		EpisodeIndex: categoryValue["episodeIndex"],
	}}
	var rawDescriptions []json.RawMessage
	if err := json.Unmarshal(item["descriptionHistory"], &rawDescriptions); err != nil || len(rawDescriptions) == 0 {
		return terms.GeneratedTerm{}, false, extractionTermContractError()
	}
	descriptions := []terms.HistoryVersion{}
	for _, rawDescription := range rawDescriptions {
		value, err := decodeTermVersionObject(rawDescription, "text", episodeIndexes...)
		if err != nil {
			return terms.GeneratedTerm{}, false, err
		}
		if strings.TrimSpace(value["text"]) != "" {
			descriptions = append(descriptions, terms.HistoryVersion{Text: strings.TrimSpace(value["text"]), EpisodeIndex: value["episodeIndex"]})
		}
	}
	if termText == "" || len(descriptions) == 0 {
		return terms.GeneratedTerm{}, false, nil
	}
	return terms.GeneratedTerm{Term: termText, ReadingHistory: readingHistory, CategoryHistory: categoryHistory, DescriptionHistory: descriptions}, true, nil
}

func decodeTermVersionObject(raw json.RawMessage, valueKey string, episodeIndexes ...string) (map[string]string, error) {
	var item map[string]json.RawMessage
	if err := json.Unmarshal(raw, &item); err != nil || len(item) != 2 || item[valueKey] == nil || item["episodeIndex"] == nil {
		return nil, extractionTermContractError()
	}
	var value string
	var episodeIndex string
	if json.Unmarshal(item[valueKey], &value) != nil || json.Unmarshal(item["episodeIndex"], &episodeIndex) != nil {
		return nil, extractionTermContractError()
	}
	if !isDigitsString(episodeIndex) {
		episodeIndex = firstDigitsSummaryString(episodeIndexes...)
	}
	if !isDigitsString(episodeIndex) {
		return nil, extractionTermContractError()
	}
	return map[string]string{valueKey: value, "episodeIndex": episodeIndex}, nil
}

func extractionTermContractError() error {
	return errors.New("OpenRouter response did not match the expected extraction term schema.")
}

func normalizeMergeProposals(values []MergeProposal) []MergeProposal {
	result := []MergeProposal{}
	seen := map[string]bool{}
	for _, value := range values {
		source := strings.TrimSpace(value.SourceCharacterID)
		target := strings.TrimSpace(value.TargetCharacterID)
		if source == "" || target == "" || source == target {
			continue
		}
		key := source + "\x00" + target
		if seen[key] {
			continue
		}
		confidence := value.Confidence
		if !(confidence >= 0 && confidence <= 1) {
			continue
		}
		seen[key] = true
		result = append(result, MergeProposal{
			SourceCharacterID:     source,
			TargetCharacterID:     target,
			Confidence:            confidence,
			Reason:                strings.TrimSpace(value.Reason),
			EffectiveEpisodeIndex: strings.TrimSpace(value.EffectiveEpisodeIndex),
		})
	}
	return result
}

func NormalizeUnresolvedMentions(values []UnresolvedMention, episodeIndexes ...string) []UnresolvedMention {
	result := []UnresolvedMention{}
	for _, value := range values {
		mention := normalizeSummaryWhitespace(value.Mention)
		episodeIndex := firstDigitsSummaryString(append([]string{value.EpisodeIndex}, episodeIndexes...)...)
		if mention == "" || episodeIndex == "" {
			continue
		}
		result = append(result, UnresolvedMention{
			Mention:      mention,
			EpisodeIndex: episodeIndex,
			Reason:       strings.TrimSpace(value.Reason),
		})
	}
	return result
}

func normalizeOpenRouterCharacter(raw json.RawMessage, processedEpisodeIndex string, fallbackEpisodeIndex string) (characters.GeneratedCharacter, bool) {
	var item map[string]json.RawMessage
	if err := json.Unmarshal(raw, &item); err != nil {
		return characters.GeneratedCharacter{}, false
	}
	characterID := decodeGeneratedString(item["characterId"])
	canonicalName, canonicalEpisodeIndex, ok := decodeGeneratedTextVersion(item["canonicalName"], processedEpisodeIndex, fallbackEpisodeIndex)
	if !ok {
		canonicalName = decodeGeneratedString(item["displayName"])
		canonicalEpisodeIndex = firstDigitsSummaryString(processedEpisodeIndex, fallbackEpisodeIndex)
		ok = canonicalName != "" && isDigitsString(canonicalEpisodeIndex)
	}
	if !ok && characterID == "" {
		return characters.GeneratedCharacter{}, false
	}
	firstAppearance := decodeGeneratedString(item["firstAppearanceEpisodeIndex"])
	if !isDigitsString(firstAppearance) {
		firstAppearance = canonicalEpisodeIndex
	}
	character := characters.GeneratedCharacter{
		CharacterID:                 characterID,
		CanonicalName:               canonicalName,
		CanonicalEpisodeIndex:       canonicalEpisodeIndex,
		FirstAppearanceEpisodeIndex: firstAppearance,
		Aliases:                     decodeGeneratedTextVersionList(item["aliases"], processedEpisodeIndex, fallbackEpisodeIndex),
		AppearanceHistory:           decodeGeneratedHistoryVersionList(item["appearanceHistory"], processedEpisodeIndex, fallbackEpisodeIndex),
		PersonalityHistory:          decodeGeneratedHistoryVersionList(item["personalityHistory"], processedEpisodeIndex, fallbackEpisodeIndex),
		SummaryHistory:              decodeGeneratedHistoryVersionList(item["summaryHistory"], processedEpisodeIndex, fallbackEpisodeIndex),
	}
	if canonicalName != "" && canonicalEpisodeIndex != "" {
		character.NameHistory = []characters.GeneratedTextVersion{{Text: canonicalName, EpisodeIndex: canonicalEpisodeIndex}}
	}
	if len(character.Aliases) == 0 && canonicalName != "" && canonicalEpisodeIndex != "" {
		character.Aliases = []characters.GeneratedTextVersion{{Text: canonicalName, EpisodeIndex: canonicalEpisodeIndex}}
	}
	if text, episodeIndex, ok := decodeGeneratedTextVersion(item["fullName"], processedEpisodeIndex, fallbackEpisodeIndex); ok {
		character.FullName = &text
		character.FullNameEpisodeIndex = episodeIndex
		character.FullNameHistory = MergeGeneratedTextVersionLists(character.FullNameHistory, []characters.GeneratedTextVersion{{Text: text, EpisodeIndex: episodeIndex}})
	}
	character.FullNameHistory = MergeGeneratedTextVersionLists(character.FullNameHistory, decodeGeneratedTextVersionList(item["fullNameHistory"], processedEpisodeIndex, fallbackEpisodeIndex))
	character.FullName, character.FullNameEpisodeIndex = LatestGeneratedTextVersionValue(character.FullName, character.FullNameEpisodeIndex, character.FullNameHistory, nil)
	if text, episodeIndex, ok := decodeGeneratedTextVersion(item["gender"], processedEpisodeIndex, fallbackEpisodeIndex); ok {
		character.Gender = &text
		character.GenderEpisodeIndex = episodeIndex
		character.GenderHistory = MergeGeneratedTextVersionLists(character.GenderHistory, []characters.GeneratedTextVersion{{Text: text, EpisodeIndex: episodeIndex}})
	}
	character.GenderHistory = MergeGeneratedTextVersionLists(character.GenderHistory, decodeGeneratedTextVersionList(item["genderHistory"], processedEpisodeIndex, fallbackEpisodeIndex))
	character.Gender, character.GenderEpisodeIndex = LatestGeneratedTextVersionValue(character.Gender, character.GenderEpisodeIndex, character.GenderHistory, nil)
	if len(character.AppearanceHistory) == 0 {
		if text := decodeGeneratedNullableString(item["appearance"]); text != "" {
			character.AppearanceHistory = []characters.GeneratedHistoryVersion{{EpisodeIndex: processedEpisodeIndex, Text: text}}
		}
	}
	if len(character.PersonalityHistory) == 0 {
		if text := decodeGeneratedNullableString(item["personality"]); text != "" {
			character.PersonalityHistory = []characters.GeneratedHistoryVersion{{EpisodeIndex: processedEpisodeIndex, Text: text}}
		}
	}
	if len(character.SummaryHistory) == 0 {
		if text := decodeGeneratedNullableString(item["summary"]); text != "" {
			character.SummaryHistory = []characters.GeneratedHistoryVersion{{EpisodeIndex: processedEpisodeIndex, Text: text}}
		}
	}
	character.Aliases = FilterGeneratedCharacterAliases(character)
	return character, true
}

func decodeGeneratedString(raw json.RawMessage) string {
	var text string
	if len(raw) == 0 || json.Unmarshal(raw, &text) != nil {
		return ""
	}
	return normalizeSummaryWhitespace(text)
}

func decodeGeneratedNullableString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	return decodeGeneratedString(raw)
}

func decodeGeneratedTextVersion(raw json.RawMessage, episodeIndexes ...string) (string, string, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", "", false
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		text = normalizeSummaryWhitespace(text)
		episodeIndex := firstDigitsSummaryString(episodeIndexes...)
		return text, episodeIndex, text != "" && isDigitsString(episodeIndex)
	}
	var version characters.GeneratedTextVersion
	if err := json.Unmarshal(raw, &version); err != nil {
		return "", "", false
	}
	text = normalizeSummaryWhitespace(version.Text)
	candidates := append([]string{version.EpisodeIndex}, episodeIndexes...)
	episodeIndex := firstDigitsSummaryString(candidates...)
	return text, episodeIndex, text != "" && isDigitsString(episodeIndex)
}

func decodeGeneratedTextVersionList(raw json.RawMessage, episodeIndexes ...string) []characters.GeneratedTextVersion {
	if len(raw) == 0 || string(raw) == "null" {
		return []characters.GeneratedTextVersion{}
	}
	var values []json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return []characters.GeneratedTextVersion{}
	}
	result := []characters.GeneratedTextVersion{}
	for _, value := range values {
		text, episodeIndex, ok := decodeGeneratedTextVersion(value, episodeIndexes...)
		if ok {
			result = append(result, characters.GeneratedTextVersion{Text: text, EpisodeIndex: episodeIndex})
		}
	}
	return NormalizeGeneratedTextVersions(result)
}

func decodeGeneratedHistoryVersionList(raw json.RawMessage, episodeIndexes ...string) []characters.GeneratedHistoryVersion {
	if len(raw) == 0 || string(raw) == "null" {
		return []characters.GeneratedHistoryVersion{}
	}
	var values []characters.GeneratedHistoryVersion
	if err := json.Unmarshal(raw, &values); err != nil {
		return []characters.GeneratedHistoryVersion{}
	}
	fallbackEpisodeIndex := FirstNonEmptyString(episodeIndexes...)
	for index := range values {
		if !isDigitsString(values[index].EpisodeIndex) {
			values[index].EpisodeIndex = fallbackEpisodeIndex
		}
	}
	return NormalizeGeneratedHistoryVersions(values)
}

func firstDigitsSummaryString(values ...string) string {
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" && isDigitsString(trimmed) {
			return trimmed
		}
	}
	return ""
}

func NormalizeGeneratedTextVersions(values []characters.GeneratedTextVersion) []characters.GeneratedTextVersion {
	result := []characters.GeneratedTextVersion{}
	seen := map[string]bool{}
	for _, value := range values {
		text := normalizeSummaryWhitespace(value.Text)
		if text == "" || !isDigitsString(value.EpisodeIndex) {
			continue
		}
		key := value.EpisodeIndex + "\x00" + text
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, characters.GeneratedTextVersion{Text: text, EpisodeIndex: value.EpisodeIndex})
	}
	sort.SliceStable(result, func(i, j int) bool {
		diff := CompareEpisodeString(result[i].EpisodeIndex, result[j].EpisodeIndex)
		if diff != 0 {
			return diff < 0
		}
		return result[i].Text < result[j].Text
	})
	return result
}

func NormalizeGeneratedHistoryVersions(values []characters.GeneratedHistoryVersion) []characters.GeneratedHistoryVersion {
	result := []characters.GeneratedHistoryVersion{}
	seen := map[string]bool{}
	for _, value := range values {
		text := normalizeSummaryWhitespace(value.Text)
		if text == "" || !isDigitsString(value.EpisodeIndex) {
			continue
		}
		key := value.EpisodeIndex + "\x00" + text
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, characters.GeneratedHistoryVersion{EpisodeIndex: value.EpisodeIndex, Text: text})
	}
	sort.SliceStable(result, func(i, j int) bool {
		diff := CompareEpisodeString(result[i].EpisodeIndex, result[j].EpisodeIndex)
		if diff != 0 {
			return diff < 0
		}
		return result[i].Text < result[j].Text
	})
	return result
}
