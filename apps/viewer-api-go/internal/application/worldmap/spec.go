package worldmap

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

const maxPromptBytes = 32 << 10

type Region struct {
	Name     string `json:"name" yaml:"name"`
	Terrain  string `json:"terrain" yaml:"terrain"`
	Climate  string `json:"climate" yaml:"climate"`
	Note     string `json:"note" yaml:"note"`
	Evidence []int  `json:"evidenceEpisodes" yaml:"evidence_episodes"`
}

type Place struct {
	Name     string `json:"name" yaml:"name"`
	Kind     string `json:"kind" yaml:"kind"`
	Region   string `json:"region" yaml:"region"`
	Note     string `json:"note" yaml:"note"`
	Evidence []int  `json:"evidenceEpisodes" yaml:"evidence_episodes"`
}

type Relation struct {
	From       string `json:"from" yaml:"from"`
	To         string `json:"to" yaml:"to"`
	Type       string `json:"type" yaml:"type"`
	Detail     string `json:"detail" yaml:"detail"`
	Confidence string `json:"confidence" yaml:"confidence"`
}

type Faction struct {
	Name      string   `json:"name" yaml:"name"`
	Territory []string `json:"territory" yaml:"territory"`
}

type Spec struct {
	Boundary  string     `json:"boundaryEpisodeIndex" yaml:"boundary_episode_index"`
	WorldName string     `json:"worldName" yaml:"world_name"`
	Regions   []Region   `json:"regions" yaml:"regions"`
	Places    []Place    `json:"places" yaml:"places"`
	Relations []Relation `json:"relations" yaml:"relations"`
	Factions  []Faction  `json:"factions" yaml:"factions"`
	Uncertain []string   `json:"uncertain" yaml:"uncertain"`
}

var styles = map[string]string{
	"parchment":  "古地図・羊皮紙風",
	"fantasy":    "ファンタジー小説の見返し地図風",
	"atlas":      "地図帳風",
	"watercolor": "水彩",
}

var (
	errInvalidSpec  = errors.New("地理情報を JSON として読み取れません。")
	errSpecBoundary = errors.New("地理情報のネタバレ境界が指定と一致しません。")
)

func decodeSpec(answer, boundary string, through int) (*Spec, error) {
	raw := strings.TrimSpace(answer)
	if len(raw) > 64<<10 {
		return nil, errInvalidSpec
	}
	if _, fenced, ok := strings.Cut("\n"+raw, "\n```"); ok {
		language, body, hasBody := strings.Cut(fenced, "\n")
		if language = strings.ToLower(strings.TrimSpace(language)); hasBody && (language == "json" || language == "") {
			if inner, closed := strings.CutSuffix(body, "\n```"); closed {
				raw = strings.TrimSpace(inner)
			}
		}
	}

	var fields struct {
		Boundary  string          `json:"boundaryEpisodeIndex"`
		WorldName json.RawMessage `json:"worldName"`
		Regions   json.RawMessage `json:"regions"`
		Places    json.RawMessage `json:"places"`
		Relations json.RawMessage `json:"relations"`
		Factions  json.RawMessage `json:"factions"`
		Uncertain json.RawMessage `json:"uncertain"`
	}
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return nil, errInvalidSpec
	}
	if fields.Boundary != boundary {
		return nil, errSpecBoundary
	}

	spec := &Spec{Boundary: boundary}
	_ = json.Unmarshal(fields.WorldName, &spec.WorldName)
	spec.Regions = decodeItems(fields.Regions, func(region Region) bool {
		return strings.TrimSpace(region.Name) != "" && validEvidence(region.Evidence, through)
	})
	spec.Places = decodeItems(fields.Places, func(place Place) bool {
		return strings.TrimSpace(place.Name) != "" && validEvidence(place.Evidence, through) &&
			slices.Contains([]string{"city", "castle", "dungeon", "landmark", "other"}, place.Kind)
	})
	names := make(map[string]bool, len(spec.Regions)+len(spec.Places))
	for _, region := range spec.Regions {
		names[region.Name] = true
	}
	for i := range spec.Places {
		if !names[spec.Places[i].Region] {
			spec.Places[i].Region = ""
		}
	}
	for _, place := range spec.Places {
		names[place.Name] = true
	}
	spec.Relations = decodeItems(fields.Relations, func(relation Relation) bool {
		return names[relation.From] && names[relation.To] &&
			slices.Contains([]string{"north_of", "adjacent", "across_sea", "on_route", "inside", "distance"}, relation.Type) &&
			slices.Contains([]string{"high", "medium", "low"}, relation.Confidence)
	})
	spec.Factions = decodeItems(fields.Factions, func(faction Faction) bool {
		return strings.TrimSpace(faction.Name) != "" && faction.Territory != nil &&
			!slices.ContainsFunc(faction.Territory, func(name string) bool { return !names[name] })
	})
	spec.Uncertain = decodeItems(fields.Uncertain, func(note string) bool { return strings.TrimSpace(note) != "" })
	return spec, nil
}

func decodeItems[T any](raw json.RawMessage, valid func(T) bool) []T {
	items := []T{}
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return items
	}
	for _, entry := range entries {
		var item T
		if json.Unmarshal(entry, &item) == nil && valid(item) {
			items = append(items, item)
		}
	}
	return items
}

func validEvidence(episodes []int, through int) bool {
	return len(episodes) > 0 && !slices.ContainsFunc(episodes, func(index int) bool {
		return index < 1 || index > through
	})
}
