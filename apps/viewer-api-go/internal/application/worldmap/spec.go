package worldmap

import (
	"encoding/json"
	"errors"
	"io"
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

var errInvalidSpec = errors.New("地理情報の形式または根拠話数が不正です。")

func decodeSpec(answer, boundary string, through int) (*Spec, error) {
	raw := strings.TrimSpace(answer)
	if raw == "" || len(raw) > 64<<10 {
		return nil, errInvalidSpec
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	var spec Spec
	if err := decoder.Decode(&spec); err != nil {
		return nil, errInvalidSpec
	}
	if err := decoder.Decode(new(any)); err != io.EOF || spec.Boundary != boundary ||
		spec.Regions == nil || spec.Places == nil || spec.Relations == nil ||
		spec.Factions == nil || spec.Uncertain == nil {
		return nil, errInvalidSpec
	}
	names := map[string]bool{}
	for _, region := range spec.Regions {
		if strings.TrimSpace(region.Name) == "" || !validEvidence(region.Evidence, through) {
			return nil, errInvalidSpec
		}
		names[region.Name] = true
	}
	for _, place := range spec.Places {
		if strings.TrimSpace(place.Name) == "" || !validEvidence(place.Evidence, through) ||
			!slices.Contains([]string{"city", "castle", "dungeon", "landmark", "other"}, place.Kind) {
			return nil, errInvalidSpec
		}
		names[place.Name] = true
	}
	for _, relation := range spec.Relations {
		if !names[relation.From] || !names[relation.To] ||
			!slices.Contains([]string{"north_of", "adjacent", "across_sea", "on_route", "inside", "distance"}, relation.Type) ||
			!slices.Contains([]string{"high", "medium", "low"}, relation.Confidence) {
			return nil, errInvalidSpec
		}
	}
	for _, faction := range spec.Factions {
		if strings.TrimSpace(faction.Name) == "" || faction.Territory == nil {
			return nil, errInvalidSpec
		}
		for _, name := range faction.Territory {
			if !names[name] {
				return nil, errInvalidSpec
			}
		}
	}
	return &spec, nil
}

func validEvidence(episodes []int, through int) bool {
	return len(episodes) > 0 && !slices.ContainsFunc(episodes, func(index int) bool {
		return index < 1 || index > through
	})
}
