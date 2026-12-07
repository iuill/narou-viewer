package characters

import (
	"database/sql"
	"sort"

	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/listpage"
)

type SummaryPage struct {
	SummaryResponse
	Page listpage.Info `json:"page"`
}

// PageTx ranks visible characters globally before filtering and paging. Only
// page members get detail histories; visible identity groups are the exception
// because their joined histories affect the global importance ranking.
func PageTx(tx *sql.Tx, novelID, boundary string, ids []string, request listpage.Request) (SummaryPage, error) {
	result := SummaryPage{SummaryResponse: SummaryResponse{Status: "not_generated", NovelID: novelID, UpToEpisodeIndex: boundary, Characters: []Character{}}, Page: request.Window(0, 0)}
	frontier, err := CommittedFrontier(tx, ids)
	order := episodeorder.FromIDs(ids)
	if err != nil || !order.Contains(frontier) || !order.Contains(boundary) {
		return result, err
	}
	result.ProcessedUpToEpisodeIndex = &frontier
	result.Status = "ready"
	visible := boundary
	if order.Before(frontier, boundary) {
		visible = frontier
		result.Status = "partial"
	}
	ranked, err := rankProfiles(tx, visible, order)
	if err != nil {
		return result, err
	}
	type candidate struct {
		profile characterProfile
		card    Character
	}
	var selected []candidate
	total := 0
	for _, p := range ranked.profiles {
		name := p.displayName(visible, order)
		if name == "" {
			continue
		}
		total++
		rank := ranked.importance[p.CharacterID]
		category := ""
		if values, ok := rank.(map[string]any); ok {
			category, _ = values["category"].(string)
		}
		if request.Includes(category) {
			selected = append(selected, candidate{p, Character{CanonicalName: name, FirstAppearanceEpisodeIndex: p.FirstAppearanceEpisodeIndex, Importance: rank}})
		}
	}
	sort.SliceStable(selected, func(i, j int) bool { return characterListLess(selected[i].card, selected[j].card, order) })
	result.Page = request.Window(total, len(selected))
	selected = selected[result.Page.Offset:result.Page.End()]
	profiles := make([]characterProfile, 0, len(selected))
	for _, item := range selected {
		profiles = append(profiles, item.profile)
	}
	result.Characters, err = ranked.project(tx, profiles, visible, order)
	return result, err
}

func characterListLess(left, right Character, order episodeorder.Order) bool {
	if l, r := importanceOrder(left.Importance), importanceOrder(right.Importance); l != r {
		return l < r
	}
	if diff := order.Compare(left.FirstAppearanceEpisodeIndex, right.FirstAppearanceEpisodeIndex); diff != 0 {
		return diff < 0
	}
	return left.CanonicalName < right.CanonicalName
}
