package terms

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/fsatomic"
	"narou-viewer/apps/viewer-api-go/internal/novelstate"
	"narou-viewer/apps/viewer-api-go/internal/state/schemaguard"
	"narou-viewer/apps/viewer-api-go/internal/state/yamlfile"

	"gopkg.in/yaml.v3"
)

const schemaVersion = 1

var SchemaContract = schemaguard.Contract{
	ID:            "VA-TERM-PROFILES",
	Path:          "term_profiles/*.yaml",
	Current:       schemaVersion,
	MissingPolicy: schemaguard.MissingReject,
}

type document struct {
	SchemaVersion             int             `yaml:"schema_version"`
	NovelID                   string          `yaml:"novel_id"`
	ProcessedUpToEpisodeIndex string          `yaml:"processed_up_to_episode_index"`
	Terms                     []GeneratedTerm `yaml:"terms"`
}

func EnsureStateDirs(stateDir string) error {
	return os.MkdirAll(filepath.Join(stateDir, "term_profiles"), 0o755)
}

func SaveGeneratedTerms(stateDir string, novelID string, processedUpToEpisodeIndex string, incoming []GeneratedTerm, replaceFromEpisodeIndex *string, order episodeorder.Order) error {
	return novelstate.WithLock(novelID, func() error {
		existing, _, ok, err := loadGeneratedTermsUnlocked(stateDir, novelID)
		if err != nil {
			return err
		}
		if !ok {
			existing = []GeneratedTerm{}
		}
		if replaceFromEpisodeIndex != nil {
			existing = ReplaceFromEpisodeIndex(existing, *replaceFromEpisodeIndex, order)
		}
		merged := ApplyTermDelta(existing, incoming)
		doc := document{
			SchemaVersion:             schemaVersion,
			NovelID:                   strings.TrimSpace(novelID),
			ProcessedUpToEpisodeIndex: strings.TrimSpace(processedUpToEpisodeIndex),
			Terms:                     merged,
		}
		raw, err := yaml.Marshal(doc)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(stateDir, "term_profiles"), 0o755); err != nil {
			return err
		}
		return fsatomic.WriteFile(profilePath(stateDir, novelID), raw, 0o644)
	})
}

func LoadGeneratedTerms(stateDir string, novelID string) ([]GeneratedTerm, *string, bool, error) {
	return loadGeneratedTermsUnlocked(stateDir, novelID)
}

func PreflightPruneNovelState(stateDir string, novelID string) error {
	novelID = strings.TrimSpace(novelID)
	if novelID == "" {
		return nil
	}
	var doc document
	_, err := yamlfile.ReadGuarded(profilePath(stateDir, novelID), SchemaContract, &doc)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func loadGeneratedTermsUnlocked(stateDir string, novelID string) ([]GeneratedTerm, *string, bool, error) {
	var doc document
	_, err := yamlfile.ReadGuarded(profilePath(stateDir, novelID), SchemaContract, &doc)
	if errors.Is(err, os.ErrNotExist) {
		return []GeneratedTerm{}, nil, false, nil
	}
	if err != nil {
		return nil, nil, false, err
	}
	processed := strings.TrimSpace(doc.ProcessedUpToEpisodeIndex)
	return ApplyTermDelta(nil, doc.Terms), &processed, true, nil
}

func LoadGeneratedTermsAtOrBefore(stateDir string, novelID string, committedFrontier string, order episodeorder.Order) ([]GeneratedTerm, *string, bool, error) {
	generated, processed, ok, err := LoadGeneratedTerms(stateDir, novelID)
	if err != nil || !ok {
		return generated, processed, ok, err
	}
	visibilityCap := minEpisode(strings.TrimSpace(committedFrontier), valueOrEmpty(processed), order)
	projected := filterGeneratedTerms(generated, func(index string) bool { return order.Within(index, visibilityCap) })
	return projected, stringPointer(visibilityCap), true, nil
}

func LoadGeneratedTermsBeforeEpisode(stateDir string, novelID string, episodeIndex string, order episodeorder.Order) ([]GeneratedTerm, *string, bool, error) {
	generated, processed, ok, err := LoadGeneratedTerms(stateDir, novelID)
	if err != nil || !ok {
		return generated, processed, ok, err
	}
	result := make([]GeneratedTerm, 0, len(generated))
	for _, term := range generated {
		term.ReadingHistory = filterTextVersions(term.ReadingHistory, func(index string) bool { return order.Before(index, episodeIndex) })
		term.CategoryHistory = filterCategoryVersions(term.CategoryHistory, func(index string) bool { return order.Before(index, episodeIndex) })
		term.DescriptionHistory = filterHistoryVersions(term.DescriptionHistory, func(index string) bool { return order.Before(index, episodeIndex) })
		term.DescriptionFacts = filterHistoryVersions(term.DescriptionFacts, func(index string) bool { return order.Before(index, episodeIndex) })
		if len(term.DescriptionHistory) > 0 || len(term.DescriptionFacts) > 0 {
			result = append(result, term)
		}
	}
	return result, processed, true, nil
}

func ApplyTermDelta(existing []GeneratedTerm, incoming []GeneratedTerm) []GeneratedTerm {
	byTerm := make(map[string]GeneratedTerm, len(existing)+len(incoming))
	order := make([]string, 0, len(existing)+len(incoming))
	for _, candidate := range append(append([]GeneratedTerm{}, existing...), incoming...) {
		key := strings.TrimSpace(candidate.Term)
		if key == "" {
			continue
		}
		current, found := byTerm[key]
		if !found {
			current = GeneratedTerm{Term: key}
			order = append(order, key)
		}
		current.Term = key
		current.ReadingHistory = mergeTextVersions(current.ReadingHistory, candidate.ReadingHistory)
		current.CategoryHistory = mergeCategoryVersions(current.CategoryHistory, candidate.CategoryHistory)
		current.DescriptionHistory = mergeHistoryVersions(current.DescriptionHistory, candidate.DescriptionHistory)
		current.DescriptionFacts = mergeFactVersions(current.DescriptionFacts, candidate.DescriptionFacts)
		byTerm[key] = current
	}
	result := make([]GeneratedTerm, 0, len(byTerm))
	for _, key := range order {
		term := byTerm[key]
		if len(term.DescriptionHistory) > 0 || len(term.DescriptionFacts) > 0 {
			result = append(result, term)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		left := firstDescriptionEpisode(result[i])
		right := firstDescriptionEpisode(result[j])
		if compared := compareEpisode(left, right); compared != 0 {
			return compared < 0
		}
		return result[i].Term < result[j].Term
	})
	return result
}

// ApplyParallelTermFacts stores episode-local facts without expanding every
// intermediate cumulative snapshot. Projection composes only the requested
// boundary's display text.
func ApplyParallelTermFacts(existing []GeneratedTerm, incoming []GeneratedTerm) []GeneratedTerm {
	facts := CombineTermFacts(incoming)
	for index := range facts {
		facts[index].DescriptionFacts = facts[index].DescriptionHistory
		facts[index].DescriptionHistory = nil
	}
	return ApplyTermDelta(existing, facts)
}

func CombineTermFacts(incoming []GeneratedTerm) []GeneratedTerm {
	byTerm := map[string]GeneratedTerm{}
	order := []string{}
	for _, candidate := range incoming {
		key := strings.TrimSpace(candidate.Term)
		if key == "" {
			continue
		}
		current, found := byTerm[key]
		if !found {
			current = GeneratedTerm{Term: key}
			order = append(order, key)
		}
		current.ReadingHistory = mergeTextVersions(current.ReadingHistory, candidate.ReadingHistory)
		current.CategoryHistory = mergeCategoryVersions(current.CategoryHistory, candidate.CategoryHistory)
		descriptions := map[string]string{}
		for _, history := range current.DescriptionHistory {
			descriptions[strings.TrimSpace(history.EpisodeIndex)] = strings.TrimSpace(history.Text)
		}
		for _, history := range candidate.DescriptionHistory {
			episodeIndex := strings.TrimSpace(history.EpisodeIndex)
			if episodeIndex != "" {
				descriptions[episodeIndex] = mergeDescriptionSnapshot(descriptions[episodeIndex], history.Text)
			}
		}
		current.DescriptionHistory = current.DescriptionHistory[:0]
		for episodeIndex, text := range descriptions {
			if text != "" {
				current.DescriptionHistory = append(current.DescriptionHistory, HistoryVersion{Text: text, EpisodeIndex: episodeIndex})
			}
		}
		sort.Slice(current.DescriptionHistory, func(i, j int) bool {
			return compareEpisode(current.DescriptionHistory[i].EpisodeIndex, current.DescriptionHistory[j].EpisodeIndex) < 0
		})
		byTerm[key] = current
	}
	result := make([]GeneratedTerm, 0, len(order))
	for _, key := range order {
		result = append(result, byTerm[key])
	}
	return result
}

func mergeDescriptionSnapshot(previous string, current string) string {
	previous = strings.TrimSpace(previous)
	current = strings.TrimSpace(current)
	switch {
	case previous == "":
		return current
	case current == "":
		return previous
	case strings.Contains(current, previous):
		return current
	case strings.Contains(previous, current):
		return previous
	default:
		return previous + " " + current
	}
}

func ReplaceFromEpisodeIndex(generated []GeneratedTerm, fromEpisodeIndex string, order episodeorder.Order) []GeneratedTerm {
	result := make([]GeneratedTerm, 0, len(generated))
	for _, term := range generated {
		term.ReadingHistory = filterTextVersions(term.ReadingHistory, func(index string) bool { return order.Before(index, fromEpisodeIndex) })
		term.CategoryHistory = filterCategoryVersions(term.CategoryHistory, func(index string) bool { return order.Before(index, fromEpisodeIndex) })
		term.DescriptionHistory = filterHistoryVersions(term.DescriptionHistory, func(index string) bool { return order.Before(index, fromEpisodeIndex) })
		term.DescriptionFacts = filterHistoryVersions(term.DescriptionFacts, func(index string) bool { return order.Before(index, fromEpisodeIndex) })
		if len(term.DescriptionHistory) > 0 || len(term.DescriptionFacts) > 0 {
			result = append(result, term)
		}
	}
	return result
}

func ProjectTerms(generated []GeneratedTerm, boundary string, order episodeorder.Order) []Term {
	type projectedTerm struct {
		term       Term
		firstIndex string
	}
	projected := make([]projectedTerm, 0, len(generated))
	for _, generatedTerm := range generated {
		descriptions := filterHistoryVersions(generatedTerm.DescriptionHistory, func(index string) bool { return order.Within(index, boundary) })
		facts := filterHistoryVersions(generatedTerm.DescriptionFacts, func(index string) bool { return order.Within(index, boundary) })
		if len(descriptions) == 0 && len(facts) == 0 {
			continue
		}
		readings := filterTextVersions(generatedTerm.ReadingHistory, func(index string) bool { return order.Within(index, boundary) })
		categories := filterCategoryVersions(generatedTerm.CategoryHistory, func(index string) bool { return order.Within(index, boundary) })
		var term Term
		first := firstDescriptionEpisode(generatedTerm)
		if order == nil {
			term = projectTerm(generatedTerm.Term, descriptions, facts, readings, categories, compareEpisode)
		} else {
			term = ProjectTermByEpisodePosition(GeneratedTerm{Term: generatedTerm.Term, DescriptionHistory: descriptions, DescriptionFacts: facts, ReadingHistory: readings, CategoryHistory: categories}, order)
			for _, versions := range [][]HistoryVersion{descriptions, facts} {
				for _, version := range versions {
					if !order.Contains(first) || order.Before(version.EpisodeIndex, first) {
						first = version.EpisodeIndex
					}
				}
			}
		}
		projected = append(projected, projectedTerm{term: term, firstIndex: first})
	}
	sort.SliceStable(projected, func(i, j int) bool {
		if compared := order.Compare(projected[i].firstIndex, projected[j].firstIndex); compared != 0 {
			return compared < 0
		}
		return projected[i].term.Term < projected[j].term.Term
	})
	result := make([]Term, len(projected))
	for index := range projected {
		result[index] = projected[index].term
	}
	return result
}

// ProjectTermByEpisodePosition projects candidate histories in the supplied order.
func ProjectTermByEpisodePosition(value GeneratedTerm, positions map[string]int) Term {
	describeEpisode := func(version HistoryVersion) string { return version.EpisodeIndex }
	descriptions := orderVersionsByEpisodePosition(value.DescriptionHistory, positions, describeEpisode)
	facts := orderVersionsByEpisodePosition(value.DescriptionFacts, positions, describeEpisode)
	readings := orderVersionsByEpisodePosition(value.ReadingHistory, positions, func(version TextVersion) string { return version.EpisodeIndex })
	categories := orderVersionsByEpisodePosition(value.CategoryHistory, positions, func(version CategoryVersion) string { return version.EpisodeIndex })
	return projectTerm(value.Term, descriptions, facts, readings, categories, func(left, right string) int {
		return cmp.Compare(positions[left], positions[right])
	})
}

func orderVersionsByEpisodePosition[T any](values []T, positions map[string]int, episode func(T) string) []T {
	var ordered []T
	for _, value := range values {
		if positions[episode(value)] > 0 {
			ordered = append(ordered, value)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool { return positions[episode(ordered[i])] < positions[episode(ordered[j])] })
	return ordered
}

func projectTerm(name string, descriptions, facts []HistoryVersion, readings []TextVersion, categories []CategoryVersion, compare func(string, string) int) Term {
	description := ""
	baseEpisode := ""
	if len(descriptions) > 0 {
		description = descriptions[len(descriptions)-1].Text
		baseEpisode = descriptions[len(descriptions)-1].EpisodeIndex
	}
	for _, fact := range facts {
		if baseEpisode == "" || compare(fact.EpisodeIndex, baseEpisode) > 0 {
			description = mergeDescriptionSnapshot(description, fact.Text)
		}
	}
	term := Term{Term: strings.TrimSpace(name), Category: CategoryOther, Description: description}
	if len(readings) > 0 {
		reading := readings[len(readings)-1].Text
		term.Reading = &reading
	}
	if len(categories) > 0 {
		term.Category = NormalizeCategory(categories[len(categories)-1].Category)
	}
	return term
}

func BuildResponse(stateDir string, novelID string, requestedBoundary string, committedFrontier string, order episodeorder.Order) (TermsResponse, error) {
	return buildResponse(stateDir, novelID, requestedBoundary, committedFrontier, nil, order)
}

// BuildScopedResponse also excludes history outside the supplied TOC prefix.
func BuildScopedResponse(stateDir, novelID, requestedBoundary, committedFrontier string, allowed map[string]bool, order episodeorder.Order) (TermsResponse, error) {
	return buildResponse(stateDir, novelID, requestedBoundary, committedFrontier, allowed, order)
}

func buildResponse(stateDir string, novelID string, requestedBoundary string, committedFrontier string, allowed map[string]bool, order episodeorder.Order) (TermsResponse, error) {
	generated, termFrontier, ok, err := LoadGeneratedTerms(stateDir, novelID)
	if err != nil {
		return TermsResponse{}, err
	}
	response := TermsResponse{Status: "not_generated", NovelID: novelID, UpToEpisodeIndex: requestedBoundary, Terms: []Term{}}
	if !ok || termFrontier == nil || strings.TrimSpace(committedFrontier) == "" {
		return response, nil
	}
	if !order.Contains(committedFrontier) || !order.Contains(requestedBoundary) {
		return response, nil
	}
	effectiveFrontier := committedFrontier
	if order.Contains(*termFrontier) {
		effectiveFrontier = minEpisode(*termFrontier, committedFrontier, order)
	} else {
		// A deleted term frontier can still cover the verified character prefix.
		// Only trust it when the saved digests prove that relationship.
		digests, err := characters.LoadGeneratedEpisodeDigests(stateDir, novelID)
		if err != nil {
			return TermsResponse{}, err
		}
		effectiveFrontier = ""
		covered := false
		for _, digest := range digests {
			if digest.EpisodeIndex == committedFrontier {
				covered = true
			}
			if digest.EpisodeIndex == *termFrontier {
				if covered {
					effectiveFrontier = committedFrontier
				}
				break
			}
		}
		if effectiveFrontier == "" {
			return response, nil
		}
	}
	response.ProcessedUpToEpisodeIndex = stringPointer(effectiveFrontier)
	visibilityCap := minEpisode(requestedBoundary, effectiveFrontier, order)
	if allowed != nil {
		generated = filterGeneratedTerms(generated, func(index string) bool { return allowed[index] })
	}
	response.Terms = ProjectTerms(generated, visibilityCap, order)
	if order.Within(requestedBoundary, effectiveFrontier) {
		response.Status = "ready"
	} else {
		response.Status = "partial"
	}
	return response, nil
}

func truncateAfter(generated []GeneratedTerm, boundary string) []GeneratedTerm {
	return filterGeneratedTerms(generated, func(index string) bool { return compareEpisode(index, boundary) <= 0 })
}

func filterGeneratedTerms(generated []GeneratedTerm, keep func(string) bool) []GeneratedTerm {
	result := make([]GeneratedTerm, 0, len(generated))
	for _, term := range generated {
		term.ReadingHistory = filterTextVersions(term.ReadingHistory, keep)
		term.CategoryHistory = filterCategoryVersions(term.CategoryHistory, keep)
		term.DescriptionHistory = filterHistoryVersions(term.DescriptionHistory, keep)
		term.DescriptionFacts = filterHistoryVersions(term.DescriptionFacts, keep)
		if len(term.DescriptionHistory) > 0 || len(term.DescriptionFacts) > 0 {
			result = append(result, term)
		}
	}
	return result
}

func mergeTextVersions(existing []TextVersion, incoming []TextVersion) []TextVersion {
	byEpisode := map[string]TextVersion{}
	for _, version := range append(append([]TextVersion{}, existing...), incoming...) {
		version.Text = strings.TrimSpace(version.Text)
		version.EpisodeIndex = strings.TrimSpace(version.EpisodeIndex)
		if version.Text != "" && version.EpisodeIndex != "" {
			byEpisode[version.EpisodeIndex] = version
		}
	}
	result := make([]TextVersion, 0, len(byEpisode))
	for _, version := range byEpisode {
		result = append(result, version)
	}
	sort.Slice(result, func(i, j int) bool { return compareEpisode(result[i].EpisodeIndex, result[j].EpisodeIndex) < 0 })
	return result
}

func mergeCategoryVersions(existing []CategoryVersion, incoming []CategoryVersion) []CategoryVersion {
	byEpisode := map[string]CategoryVersion{}
	for _, version := range append(append([]CategoryVersion{}, existing...), incoming...) {
		version.EpisodeIndex = strings.TrimSpace(version.EpisodeIndex)
		if version.EpisodeIndex != "" {
			version.Category = NormalizeCategory(strings.TrimSpace(version.Category))
			byEpisode[version.EpisodeIndex] = version
		}
	}
	result := make([]CategoryVersion, 0, len(byEpisode))
	for _, version := range byEpisode {
		result = append(result, version)
	}
	sort.Slice(result, func(i, j int) bool { return compareEpisode(result[i].EpisodeIndex, result[j].EpisodeIndex) < 0 })
	return result
}

func mergeHistoryVersions(existing []HistoryVersion, incoming []HistoryVersion) []HistoryVersion {
	byEpisode := map[string]HistoryVersion{}
	for _, version := range append(append([]HistoryVersion{}, existing...), incoming...) {
		version.Text = strings.TrimSpace(version.Text)
		version.EpisodeIndex = strings.TrimSpace(version.EpisodeIndex)
		if version.Text != "" && version.EpisodeIndex != "" {
			byEpisode[version.EpisodeIndex] = version
		}
	}
	result := make([]HistoryVersion, 0, len(byEpisode))
	for _, version := range byEpisode {
		result = append(result, version)
	}
	sort.Slice(result, func(i, j int) bool { return compareEpisode(result[i].EpisodeIndex, result[j].EpisodeIndex) < 0 })
	return result
}

func mergeFactVersions(existing []HistoryVersion, incoming []HistoryVersion) []HistoryVersion {
	byEpisode := map[string]HistoryVersion{}
	for _, version := range append(append([]HistoryVersion{}, existing...), incoming...) {
		version.Text = strings.TrimSpace(version.Text)
		version.EpisodeIndex = strings.TrimSpace(version.EpisodeIndex)
		if version.Text == "" || version.EpisodeIndex == "" {
			continue
		}
		current := byEpisode[version.EpisodeIndex]
		current.EpisodeIndex = version.EpisodeIndex
		current.Text = mergeDescriptionSnapshot(current.Text, version.Text)
		byEpisode[version.EpisodeIndex] = current
	}
	result := make([]HistoryVersion, 0, len(byEpisode))
	for _, version := range byEpisode {
		result = append(result, version)
	}
	sort.Slice(result, func(i, j int) bool { return compareEpisode(result[i].EpisodeIndex, result[j].EpisodeIndex) < 0 })
	return result
}

func firstDescriptionEpisode(term GeneratedTerm) string {
	first := ""
	for _, versions := range [][]HistoryVersion{term.DescriptionHistory, term.DescriptionFacts} {
		for _, version := range versions {
			if first == "" || compareEpisode(version.EpisodeIndex, first) < 0 {
				first = version.EpisodeIndex
			}
		}
	}
	return first
}

func filterTextVersions(versions []TextVersion, keep func(string) bool) []TextVersion {
	result := make([]TextVersion, 0, len(versions))
	for _, version := range versions {
		if keep(version.EpisodeIndex) {
			result = append(result, version)
		}
	}
	return result
}

func filterCategoryVersions(versions []CategoryVersion, keep func(string) bool) []CategoryVersion {
	result := make([]CategoryVersion, 0, len(versions))
	for _, version := range versions {
		if keep(version.EpisodeIndex) {
			result = append(result, version)
		}
	}
	return result
}

func filterHistoryVersions(versions []HistoryVersion, keep func(string) bool) []HistoryVersion {
	result := make([]HistoryVersion, 0, len(versions))
	for _, version := range versions {
		if keep(version.EpisodeIndex) {
			result = append(result, version)
		}
	}
	return result
}

func compareEpisode(left, right string) int {
	return episodeorder.Numeric(strings.TrimSpace(left), strings.TrimSpace(right))
}

func minEpisode(left string, right string, order episodeorder.Order) string {
	if strings.TrimSpace(left) == "" {
		return strings.TrimSpace(right)
	}
	if strings.TrimSpace(right) == "" || order.Compare(left, right) <= 0 {
		return strings.TrimSpace(left)
	}
	return strings.TrimSpace(right)
}

func profilePath(stateDir string, novelID string) string {
	return filepath.Join(stateDir, "term_profiles", strings.TrimSpace(novelID)+".yaml")
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func stringPointer(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
