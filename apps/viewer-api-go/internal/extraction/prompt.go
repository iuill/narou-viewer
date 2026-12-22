package extraction

import (
	"sort"
	"strconv"
	"strings"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func BuildDefaultSystemPrompt() string {
	return strings.Join([]string{
		"あなたは日本語の普通の物語小説から、キャラクター情報と作品固有の用語情報の差分を同時抽出する専用アシスタントです。",
		"本文に明示された事実だけを使い、推測や補完はしないでください。",
		"出力は必ず JSON 形式の差分更新だけにしてください。",
		"最優先方針: 抽出対象は「人として登場する個人キャラクター」だけです。",
		"入力の candidateCharacters は今回の本文に関係しそうな既存人物候補だけです。",
		"既存人物候補に紐づく新情報は characterUpdates に characterId を指定して入れてください。",
		"characterUpdates は今回の episodes で新しく判明した差分だけを書き、過去の名前・別名・履歴を再出力しないでください。firstAppearanceEpisodeIndex は null にしてください。",
		"候補にない新人物は newCharacters に入れてください。candidateCharacters が空の場合は、本文に明示的に登場する人物をすべて newCharacters に入れてください。",
		"既存全キャラクターを再出力しないでください。ただし初回抽出で candidateCharacters が空の場合、検出した人物を省略しないでください。",
		"aliases は本人を指す固有名・通称・表記揺れだけにしてください。「先生」「隊長」「伯母さん」「鍵の人」のような役職・関係・説明だけの語は aliases に入れず、必要なら summaryHistory に書いてください。",
		"本文が同一人物だと明示する複数IDは mergeProposals に入れてください。推測だけでmergeしないでください。",
		"appearanceHistory は身体的外見だけを書いてください。",
		"personalityHistory には持続的な性向だけを書いてください。",
		"fullName や gender が話数により変化・判明する場合は、最新値だけでなく fullNameHistory / genderHistory に時点ごとの値を残してください。",
		"summaryHistory には、その時点で新しく分かった人物像、立場、関係性、主要な行動を 1〜2 文で短く要約してください。",
		"各履歴項目は episodeIndex と text を必ず持ちます。",
		"履歴と用語versionの text、mergeProposals の sourceCharacterId / targetCharacterId、unresolvedMentions の mention には、空文字や空白だけの値を入れないでください。情報がなければその項目自体を配列へ追加しないでください。",
		"同じ内容を重複して入れないでください。",
		"terms には人物名を含めず、組織・場所・物品・技能・種族・出来事などの作品固有語だけを入れてください。",
		"term の category は organization / place / item / skill / race / event / other のいずれかです。",
		"reading は本文中の明示的なルビ、または表記自体が読みとして明示された場合だけ記録し、読みを推測しないでください。不明なら null にしてください。",
		"term の descriptionHistory は差分断片ではなく、その話時点までの既知情報をまとめた自己完結型 snapshot にしてください。未来話の情報を混ぜないでください。",
	}, " ")
}

func ResolveSystemPrompt(systemPromptOverride *string) string {
	if systemPromptOverride != nil && strings.TrimSpace(*systemPromptOverride) != "" {
		return strings.TrimSpace(*systemPromptOverride)
	}
	return BuildDefaultSystemPrompt()
}

// BuildPromptPayload lets transports add their own episode-reference metadata
// before encoding, without serializing and re-decoding the body text.
func BuildPromptPayload(novelID string, upToEpisodeIndex string, knownCharacters []characters.GeneratedCharacter, knownTerms []terms.GeneratedTerm, batch Batch, unresolvedMentions []characters.GeneratedUnresolvedMention) map[string]any {
	candidateCharacters := CandidateCards(knownCharacters, batch)
	candidateTerms := TermCandidateCards(knownTerms, batch)
	payload := map[string]any{
		"novelId":             novelID,
		"upToEpisodeIndex":    upToEpisodeIndex,
		"candidateCharacters": candidateCharacters,
		"knownTerms":          candidateTerms,
		"episodes":            chunkPromptPayload(batch.Chunks),
		"outputContract":      "Return only delta fields: newCharacters, characterUpdates, mergeProposals, unresolvedMentions, terms. Required content strings must not be empty or whitespace-only. terms must always be present; use [] when there is no term delta. If candidateCharacters is empty, put every explicitly appearing person in newCharacters.",
	}
	if len(candidateCharacters) == 0 {
		payload["generationTask"] = "initialCharacterExtraction"
		payload["initialExtractionInstruction"] = "candidateCharacters is empty. Extract all individual human characters explicitly appearing in episodes into newCharacters; do not return an empty delta unless the episodes contain no people."
	}
	if unresolved := unresolvedMentionPromptPayload(unresolvedMentions); len(unresolved) > 0 {
		payload["unresolvedMentions"] = unresolved
	}
	return payload
}

func TermCandidateCards(values []terms.GeneratedTerm, batch Batch) []map[string]any {
	if len(values) == 0 {
		return []map[string]any{}
	}
	type scoredTerm struct {
		value         terms.GeneratedTerm
		latestEpisode string
		position      int
		mentioned     bool
	}
	positions := batch.TOCPositions
	if positions == nil && len(values) > 0 {
		positions = termHistoryPositionsByEpisodeID(values)
	}
	batchText := batchTextForCandidateSearch(batch)
	scored := make([]scoredTerm, 0, len(values))
	for _, value := range values {
		term := strings.TrimSpace(value.Term)
		if term == "" {
			continue
		}
		latest, position := latestTermEpisodeByPosition(value, positions)
		if latest != "" {
			scored = append(scored, scoredTerm{value, latest, position, strings.Contains(batchText, term)})
		}
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].mentioned != scored[j].mentioned {
			return scored[i].mentioned
		}
		if scored[i].position != scored[j].position {
			return scored[i].position > scored[j].position
		}
		return scored[i].value.Term < scored[j].value.Term
	})
	if len(scored) > 16 {
		scored = scored[:16]
	}
	result := make([]map[string]any, 0, len(scored))
	for _, candidate := range scored {
		projected := terms.ProjectTermByEpisodePosition(candidate.value, positions)
		card := map[string]any{
			"term":               projected.Term,
			"category":           projected.Category,
			"latestDescription":  truncateTermCandidateDescription(projected.Description),
			"latestEpisodeIndex": candidate.latestEpisode,
			"reading":            nil,
		}
		if projected.Reading != nil {
			card["reading"] = *projected.Reading
		}
		result = append(result, card)
	}
	return result
}

func truncateTermCandidateDescription(value string) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= termCandidateDescriptionMaxRunes {
		return string(runes)
	}
	head := termCandidateDescriptionMaxRunes / 2
	tail := termCandidateDescriptionMaxRunes - head
	return string(runes[:head]) + " … " + string(runes[len(runes)-tail:])
}

// Without a TOC, rank the known histories by numeric ID rather than dropping all candidates.
func termHistoryPositionsByEpisodeID(values []terms.GeneratedTerm) map[string]int {
	positions := map[string]int{}
	add := func(id string) {
		if isDigitsString(id) {
			positions[id] = 0
		}
	}
	for _, value := range values {
		for _, histories := range [][]terms.HistoryVersion{value.DescriptionHistory, value.DescriptionFacts} {
			for _, history := range histories {
				add(history.EpisodeIndex)
			}
		}
		for _, history := range value.ReadingHistory {
			add(history.EpisodeIndex)
		}
		for _, history := range value.CategoryHistory {
			add(history.EpisodeIndex)
		}
	}
	indexes := make([]string, 0, len(positions))
	for index := range positions {
		indexes = append(indexes, index)
	}
	sort.Slice(indexes, func(i, j int) bool { return CompareEpisodeString(indexes[i], indexes[j]) < 0 })
	rank := 0
	for i, index := range indexes {
		if i == 0 || CompareEpisodeString(indexes[i-1], index) != 0 {
			rank++
		}
		positions[index] = rank
	}
	return positions
}

func latestTermEpisodeByPosition(value terms.GeneratedTerm, positions map[string]int) (string, int) {
	latest, position := "", 0
	for _, histories := range [][]terms.HistoryVersion{value.DescriptionHistory, value.DescriptionFacts} {
		for _, history := range histories {
			if rank := positions[history.EpisodeIndex]; rank > position {
				latest, position = history.EpisodeIndex, rank
			}
		}
	}
	return latest, position
}

func unresolvedMentionPromptPayload(values []characters.GeneratedUnresolvedMention) []map[string]any {
	if len(values) == 0 {
		return nil
	}
	values = append([]characters.GeneratedUnresolvedMention{}, values...)
	sort.SliceStable(values, func(i, j int) bool {
		diff := CompareEpisodeString(values[i].EpisodeIndex, values[j].EpisodeIndex)
		if diff != 0 {
			return diff > 0
		}
		return values[i].Mention < values[j].Mention
	})
	result := []map[string]any{}
	for _, value := range values {
		mention := strings.TrimSpace(value.Mention)
		episodeIndex := strings.TrimSpace(value.EpisodeIndex)
		if mention == "" || episodeIndex == "" {
			continue
		}
		item := map[string]any{
			"mention":      mention,
			"episodeIndex": episodeIndex,
		}
		if strings.TrimSpace(value.Reason) != "" {
			item["reason"] = strings.TrimSpace(value.Reason)
		}
		if len(value.CandidateIDs) > 0 {
			item["candidateIds"] = value.CandidateIDs
		}
		result = append(result, item)
		if len(result) >= 32 {
			break
		}
	}
	return result
}

func CandidateCards(values []characters.GeneratedCharacter, batch Batch) []map[string]any {
	type scored struct {
		value        characters.GeneratedCharacter
		score        int
		exactMatch   bool
		matchedNames []string
	}
	if len(values) == 0 {
		return []map[string]any{}
	}
	batchText := strings.ToLower(batchTextForCandidateSearch(batch))
	keysByCandidate := make([][]string, len(values))
	frequency := make(map[string]int)
	for index, value := range values {
		keys := GeneratedIdentityKeys(value)
		addIdentityFrequency(frequency, keys)
		keysByCandidate[index] = keys
	}
	scoredValues := []scored{}
	for index, value := range values {
		score := MaxInt(0, 1000-index)
		exactMatch := false
		matchedNames := []string{}
		for _, name := range keysByCandidate[index] {
			normalized := strings.ToLower(strings.TrimSpace(name))
			if normalized != "" && !isGenericCharacterAlias(name) && strings.Contains(batchText, normalized) {
				matchedNames = append(matchedNames, strings.TrimSpace(name))
				if ExactCandidateKey(normalized, frequency) {
					exactMatch = true
				}
				score += 10000 + len([]rune(normalized))*20
			}
		}
		score += latestGeneratedCharacterEpisode(value, batch.TOCPositions)
		scoredValues = append(scoredValues, scored{value: value, score: score, exactMatch: exactMatch, matchedNames: matchedNames})
	}
	sort.SliceStable(scoredValues, func(i, j int) bool {
		if scoredValues[i].score != scoredValues[j].score {
			return scoredValues[i].score > scoredValues[j].score
		}
		return scoredValues[i].value.CanonicalName < scoredValues[j].value.CanonicalName
	})
	cards := []map[string]any{}
	recencySlots := 8
	for _, scoredValue := range scoredValues {
		if !scoredValue.exactMatch {
			continue
		}
		cards = append(cards, candidateCardWithOrder(scoredValue.value, batch.TOCPositions, scoredValue.matchedNames...))
		recencySlots--
	}
	if recencySlots < 0 {
		recencySlots = 0
	}
	for _, scoredValue := range scoredValues {
		if recencySlots <= 0 {
			break
		}
		if scoredValue.exactMatch {
			continue
		}
		cards = append(cards, candidateCardWithOrder(scoredValue.value, batch.TOCPositions, scoredValue.matchedNames...))
		recencySlots--
	}
	return cards
}

func IdentityFrequency(values []characters.GeneratedCharacter) map[string]int {
	frequency := map[string]int{}
	for _, value := range values {
		addIdentityFrequency(frequency, GeneratedIdentityKeys(value))
	}
	return frequency
}

func addIdentityFrequency(frequency map[string]int, keys []string) {
	seen := map[string]bool{}
	for _, key := range keys {
		normalized := strings.ToLower(strings.TrimSpace(key))
		if normalized == "" || strings.HasPrefix(normalized, "id:") || seen[normalized] {
			continue
		}
		seen[normalized] = true
		frequency[normalized]++
	}
}

func ExactCandidateKey(normalized string, frequency map[string]int) bool {
	return len([]rune(normalized)) >= 2 && frequency[normalized] == 1
}

func batchTextForCandidateSearch(batch Batch) string {
	parts := []string{}
	for _, chunk := range batch.Chunks {
		parts = append(parts, chunk.Title, chunk.Text)
	}
	return strings.Join(parts, "\n")
}

func candidateCardWithOrder(value characters.GeneratedCharacter, order episodeorder.Order, preferredAliases ...string) map[string]any {
	aliases := []string{}
	seenAliases := map[string]bool{}
	for _, alias := range preferredAliases {
		alias = strings.TrimSpace(alias)
		if alias == "" || strings.HasPrefix(strings.ToLower(alias), "id:") || alias == strings.TrimSpace(value.CanonicalName) || isGenericCharacterAlias(alias) || seenAliases[alias] {
			continue
		}
		seenAliases[alias] = true
		aliases = append(aliases, alias)
	}
	for _, alias := range value.Aliases {
		text := strings.TrimSpace(alias.Text)
		if text != "" && !isGenericCharacterAlias(text) && !seenAliases[text] {
			seenAliases[text] = true
			aliases = append(aliases, text)
		}
	}
	if len(aliases) > 8 {
		aliases = aliases[:8]
	}
	return map[string]any{
		"characterId":          value.CharacterID,
		"displayName":          value.CanonicalName,
		"aliases":              aliases,
		"firstAppearance":      FirstNonEmptyString(value.FirstAppearanceEpisodeIndex, value.CanonicalEpisodeIndex),
		"identitySummary":      LatestGeneratedHistoryText(value.SummaryHistory, order),
		"recentAppearanceFact": LatestGeneratedHistoryText(value.AppearanceHistory, order),
		"recentPersonality":    LatestGeneratedHistoryText(value.PersonalityHistory, order),
	}
}

func LatestGeneratedHistoryText(values []characters.GeneratedHistoryVersion, order episodeorder.Order) string {
	if len(values) == 0 {
		return ""
	}
	copied := append([]characters.GeneratedHistoryVersion{}, values...)
	sort.SliceStable(copied, func(i, j int) bool {
		return order.Compare(copied[i].EpisodeIndex, copied[j].EpisodeIndex) > 0
	})
	return copied[0].Text
}

func latestGeneratedCharacterEpisode(value characters.GeneratedCharacter, order episodeorder.Order) int {
	latest := FirstNonEmptyString(value.FirstAppearanceEpisodeIndex, value.CanonicalEpisodeIndex)
	for _, list := range [][]characters.GeneratedHistoryVersion{value.AppearanceHistory, value.PersonalityHistory, value.SummaryHistory} {
		for _, history := range list {
			if order.Compare(history.EpisodeIndex, latest) > 0 {
				latest = history.EpisodeIndex
			}
		}
	}
	if order != nil {
		return order[latest]
	}
	number, _ := strconv.Atoi(latest)
	return number
}

func chunkPromptPayload(chunks []Chunk) []map[string]any {
	result := make([]map[string]any, 0, len(chunks))
	for _, chunk := range chunks {
		result = append(result, map[string]any{
			"episodeIndex": chunk.EpisodeIndex,
			"title":        chunk.Title,
			"chapter":      chunk.Chapter,
			"subchapter":   chunk.Subchapter,
			"chunk":        strconv.Itoa(chunk.ChunkIndex) + "/" + strconv.Itoa(chunk.ChunkCount),
			"text":         chunk.Text,
		})
	}
	return result
}

func FirstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
