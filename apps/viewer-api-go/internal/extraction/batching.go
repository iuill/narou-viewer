package extraction

import (
	"errors"
	"fmt"
	"html"
	"os"
	"regexp"
	"strconv"
	"strings"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/library"
)

var htmlTagPattern = regexp.MustCompile(`<[^>]+>`)
var htmlScriptPattern = regexp.MustCompile(`(?is)<script[\s\S]*?</script>`)
var htmlStylePattern = regexp.MustCompile(`(?is)<style[\s\S]*?</style>`)

func Limits() (int, int) {
	return PositiveEnvInt("EXTRACTION_MAX_CHUNK_CHARS", defaultExtractionMaxChunkChars),
		PositiveEnvInt("EXTRACTION_MAX_BATCH_CHARS", defaultExtractionMaxBatchChars)
}

func PositiveEnvInt(name string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name)))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func normalizeSummaryWhitespace(source string) string {
	return strings.TrimSpace(strings.Join(strings.Fields(strings.ReplaceAll(source, "\u00a0", " ")), " "))
}

func stripSummaryHTML(source string) string {
	withoutScript := htmlScriptPattern.ReplaceAllString(source, " ")
	withoutStyle := htmlStylePattern.ReplaceAllString(withoutScript, " ")
	withoutTags := htmlTagPattern.ReplaceAllString(withoutStyle, " ")
	return normalizeSummaryWhitespace(html.UnescapeString(withoutTags))
}

func RenderInlineTokens(tokens []library.ReaderInline) string {
	parts := []string{}
	for _, token := range tokens {
		switch token.Type {
		case "text", "ruby", "tcy":
			parts = append(parts, token.Text)
		case "lineBreak":
			parts = append(parts, "\n")
		case "link":
			parts = append(parts, RenderInlineTokens(token.Children))
		}
	}
	return strings.Join(parts, "")
}

func RenderBlock(block library.ReaderBlock) string {
	switch block.Type {
	case "meta", "title":
		return block.Text
	case "paragraph":
		return RenderInlineTokens(block.Inlines)
	case "html":
		if strings.TrimSpace(block.PlainText) != "" {
			return block.PlainText
		}
		return stripSummaryHTML(block.HTML)
	case "image":
		values := []string{}
		if block.Alt != nil && strings.TrimSpace(*block.Alt) != "" {
			values = append(values, strings.TrimSpace(*block.Alt))
		}
		if block.Title != nil && strings.TrimSpace(*block.Title) != "" {
			values = append(values, strings.TrimSpace(*block.Title))
		}
		return strings.Join(values, " ")
	default:
		return ""
	}
}

func ExtractEpisodeText(episode EpisodeInput) string {
	parts := []string{}
	for _, block := range episode.ReaderDocument.Blocks {
		if block.Type != "paragraph" && block.Type != "html" && block.Type != "image" {
			continue
		}
		rendered := RenderBlock(block)
		if strings.TrimSpace(rendered) != "" {
			parts = append(parts, rendered)
		}
	}
	text := normalizeSummaryWhitespace(strings.Join(parts, " "))
	if text != "" {
		return text
	}
	return stripSummaryHTML(episode.HTML)
}

func splitSummarySentenceChunks(text string, maxChars int) []string {
	normalized := normalizeSummaryWhitespace(text)
	if normalized == "" {
		return []string{}
	}
	if len([]rune(normalized)) <= maxChars {
		return []string{normalized}
	}
	fragments := splitSummaryFragments(normalized)
	chunks := []string{}
	current := ""
	for _, fragment := range fragments {
		next := fragment
		if current != "" {
			next = current + fragment
		}
		if len([]rune(next)) <= maxChars {
			current = next
			continue
		}
		if current != "" {
			chunks = append(chunks, current)
			current = ""
		}
		if len([]rune(fragment)) <= maxChars {
			current = fragment
			continue
		}
		pieces := splitRunesEvery(fragment, maxChars)
		for index, piece := range pieces {
			if index == len(pieces)-1 && len([]rune(piece)) < maxChars {
				current = piece
			} else {
				chunks = append(chunks, piece)
			}
		}
	}
	if current != "" {
		chunks = append(chunks, current)
	}
	return chunks
}

func splitSummaryFragments(text string) []string {
	fragments := []string{}
	start := 0
	runes := []rune(text)
	for index, r := range runes {
		switch r {
		case '。', '！', '？', '!', '?':
			fragment := strings.TrimSpace(string(runes[start : index+1]))
			if fragment != "" {
				fragments = append(fragments, fragment)
			}
			start = index + 1
		}
	}
	if start < len(runes) {
		fragment := strings.TrimSpace(string(runes[start:]))
		if fragment != "" {
			fragments = append(fragments, fragment)
		}
	}
	return fragments
}

func splitRunesEvery(text string, maxChars int) []string {
	runes := []rune(text)
	pieces := []string{}
	for offset := 0; offset < len(runes); offset += maxChars {
		end := offset + maxChars
		if end > len(runes) {
			end = len(runes)
		}
		pieces = append(pieces, string(runes[offset:end]))
	}
	return pieces
}

func CreateChunksFromText(episode EpisodeInput, text string, maxChunkChars int) []Chunk {
	textChunks := splitSummarySentenceChunks(text, maxChunkChars)
	if len(textChunks) == 0 {
		textChunks = []string{""}
	}
	chunks := make([]Chunk, 0, len(textChunks))
	for index, text := range textChunks {
		chunks = append(chunks, Chunk{
			EpisodeIndex: episode.EpisodeIndex,
			Title:        episode.Title,
			Chapter:      episode.Chapter,
			Subchapter:   episode.Subchapter,
			ChunkIndex:   index + 1,
			ChunkCount:   len(textChunks),
			Text:         text,
		})
	}
	return chunks
}

func CreateBatches(chunks []Chunk, maxBatchChars int) []Batch {
	return CreateBatchesWithBudget(chunks, BatchBudget{MaxTextChars: maxBatchChars})
}

func CreateBatchesWithBudget(chunks []Chunk, budget BatchBudget) []Batch {
	return CreateBatchesWithBudgetProgress(chunks, budget, nil)
}

// CreateBatchesWithBudgetProgress reports the number of chunks assigned to batches.
func CreateBatchesWithBudgetProgress(chunks []Chunk, budget BatchBudget, report func(int)) []Batch {
	rawBatches := [][]Chunk{}
	current := []Chunk{}
	currentChars := 0
	currentTokens := 0
	for index, chunk := range chunks {
		chunkChars := len([]rune(chunk.Text))
		chunkTokens := ChunkTokenCost(chunk)
		if len(current) > 0 && BudgetExceeded(currentChars+chunkChars, currentTokens+chunkTokens, budget) {
			rawBatches = append(rawBatches, current)
			current = []Chunk{}
			currentChars = 0
			currentTokens = 0
		}
		current = append(current, chunk)
		currentChars += chunkChars
		currentTokens += chunkTokens
		if report != nil && index+1 < len(chunks) {
			report(index + 1)
		}
	}
	if len(current) > 0 {
		rawBatches = append(rawBatches, current)
	}
	batches := make([]Batch, 0, len(rawBatches))
	for index, raw := range rawBatches {
		batches = append(batches, Batch{
			BatchIndex:     index + 1,
			BatchCount:     len(rawBatches),
			EpisodeIndexes: UniqueChunkEpisodeIndexes(raw),
			Chunks:         raw,
		})
	}
	if report != nil {
		report(len(chunks))
	}
	return batches
}

func BudgetExceeded(chars int, tokens int, budget BatchBudget) bool {
	if budget.MaxTextTokens > 0 {
		return tokens > budget.MaxTextTokens
	}
	if budget.MaxTextChars > 0 {
		return chars > budget.MaxTextChars
	}
	return false
}

func ChunkTokenCost(chunk Chunk) int {
	// Include a small per-chunk overhead for episode metadata and JSON punctuation.
	return ai.EstimateTokenCount(chunk.Text) + 32
}

func UniqueChunkEpisodeIndexes(chunks []Chunk) []string {
	result := []string{}
	seen := map[string]bool{}
	for _, chunk := range chunks {
		if seen[chunk.EpisodeIndex] {
			continue
		}
		seen[chunk.EpisodeIndex] = true
		result = append(result, chunk.EpisodeIndex)
	}
	return result
}

const (
	structuredOutputMaxEnumValues      = 1000
	extractionSchemaReservedEnumValues = 7
)

func FitsStructuredOutputEpisodeIndexEnum(values []string) bool {
	seen := map[string]bool{}
	count := 0
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		count++
	}
	return count+extractionSchemaReservedEnumValues <= structuredOutputMaxEnumValues
}

type BatchFitFunc func(Batch) (bool, error)

func PlanRuntimeBatch(template Batch, chunks []Chunk, fits BatchFitFunc) (Batch, []Chunk, error) {
	if len(chunks) == 0 {
		return RuntimeBatch(template, nil), nil, nil
	}
	for index, chunk := range chunks {
		candidate := RuntimeBatch(template, chunks[:index+1])
		ok, err := fits(candidate)
		if err != nil {
			return Batch{}, nil, err
		}
		if ok {
			continue
		}
		if index > 0 {
			return RuntimeBatch(template, chunks[:index]), chunks[index:], nil
		}
		split, err := SplitOversizedChunkBatch(RuntimeBatch(template, []Chunk{chunk}), fits)
		if err != nil {
			return Batch{}, nil, err
		}
		if len(split) == 0 {
			return Batch{}, nil, errors.New("extraction batch split returned no chunks")
		}
		remaining := []Chunk{}
		for _, batch := range split[1:] {
			remaining = append(remaining, batch.Chunks...)
		}
		remaining = append(remaining, chunks[index+1:]...)
		return split[0], remaining, nil
	}
	return RuntimeBatch(template, chunks), nil, nil
}

func RuntimeBatch(template Batch, chunks []Chunk) Batch {
	template.EpisodeIndexes = UniqueChunkEpisodeIndexes(chunks)
	template.Chunks = append([]Chunk{}, chunks...)
	return template
}

func SplitOversizedChunkBatch(batch Batch, fits BatchFitFunc) ([]Batch, error) {
	if len(batch.Chunks) != 1 {
		return []Batch{batch}, nil
	}
	chunk := batch.Chunks[0]
	runes := []rune(chunk.Text)
	if len(runes) <= 1 {
		return nil, fmt.Errorf("extraction batch cannot fit in model context even after splitting: episodeIndex=%s", chunk.EpisodeIndex)
	}
	mid := len(runes) / 2
	if mid < 1 {
		mid = 1
	}
	left := chunk
	left.Text = string(runes[:mid])
	left.ChunkCount = MaxInt(chunk.ChunkCount, 2)
	right := chunk
	right.Text = string(runes[mid:])
	right.ChunkIndex = chunk.ChunkIndex + 1
	right.ChunkCount = MaxInt(chunk.ChunkCount, 2)
	pieces := []Batch{}
	for _, piece := range []Chunk{left, right} {
		pieceBatch := RuntimeBatch(batch, []Chunk{piece})
		ok, err := fits(pieceBatch)
		if err != nil {
			return nil, err
		}
		if ok {
			pieces = append(pieces, pieceBatch)
			continue
		}
		split, err := SplitOversizedChunkBatch(pieceBatch, fits)
		if err != nil {
			return nil, err
		}
		pieces = append(pieces, split...)
	}
	return pieces, nil
}

const (
	defaultPromptReserveTokens       = 2048
	defaultMinBatchTokens            = 512
	defaultMaxCompletionTokens       = 12000
	termCandidateDescriptionMaxRunes = 1200
)

func ResolveBatchBudget(fallbackChars int, contextLength int, maxCompletionTokens int) BatchBudget {
	budget := BatchBudget{MaxTextChars: fallbackChars, MaxTextTokens: TokensFromChars(fallbackChars)}
	if contextLength <= 0 {
		return budget
	}
	outputReserve := maxCompletionTokens
	if outputReserve <= 0 {
		outputReserve = defaultMaxCompletionTokens
	}
	available := contextLength - outputReserve - defaultPromptReserveTokens
	if available <= 0 {
		return budget
	}
	tokenBudget := available / 4
	if tokenBudget < defaultMinBatchTokens {
		tokenBudget = available
	}
	if tokenBudget < 1 {
		return budget
	}
	return BatchBudget{MaxTextTokens: tokenBudget}
}

func TokensFromChars(chars int) int {
	if chars <= 0 {
		return 0
	}
	return chars
}
