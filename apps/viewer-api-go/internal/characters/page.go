package characters

import (
	"database/sql"
	"sort"

	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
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
	profiles, importance, ordinals, err := rankProfiles(tx, ids, visible, order, true)
	if err != nil {
		return result, err
	}
	type candidate struct {
		profile characterProfile
		card    Character
	}
	var selected []candidate
	total := 0
	for _, p := range profiles {
		name := p.displayName(visible, order)
		if name == "" {
			continue
		}
		total++
		rank := importance[p.CharacterID]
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
	owners := []int{}
	for _, v := range selected {
		if id, ok := ordinals[v.profile.CharacterID]; ok {
			owners = append(owners, id)
		}
	}
	details := map[string]characterProfile{}
	if len(owners) > 0 {
		rows, err := readCharacterRows(tx, extractiondb.Profiles, owners, false)
		if err != nil {
			return result, err
		}
		for _, v := range rows {
			details[v.record.CharacterID] = v.profile()
		}
	}
	for _, v := range selected {
		p := v.profile
		if detail, ok := details[p.CharacterID]; ok {
			p = detail
		}
		result.Characters = append(result.Characters, p.toCharacter(visible, v.card.Importance, order))
	}
	return result, nil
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
