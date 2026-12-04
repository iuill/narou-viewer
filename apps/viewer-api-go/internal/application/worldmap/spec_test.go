package worldmap

import (
	"errors"
	"strings"
	"testing"
)

func TestDecodeSpecKeepsSupportedItems(t *testing.T) {
	const mixed = `{"boundaryEpisodeIndex":"4","regions":[{"name":"山地","evidenceEpisodes":[1]},{"name":"未来の島","evidenceEpisodes":[3]},{"name":"根拠なし","evidenceEpisodes":[]}],"places":[{"name":"港","kind":"city","region":"未来の島","evidenceEpisodes":[2]},{"name":"不明な建物","kind":"unknown","evidenceEpisodes":[1]},{"name":"不正な根拠","kind":"city","evidenceEpisodes":"1"}],"relations":[{"from":"港","to":"山地","type":"adjacent","confidence":"low"},{"from":"港","to":"未来の島","type":"adjacent","confidence":"high"}],"factions":[{"name":"連合","territory":["港"]},{"name":"未確認","territory":["未来の島"]}],"uncertain":["距離は不明",false]}`
	spec, err := decodeSpec("以下が JSON です。\r\n\r\n```JSON\r\n"+mixed+"\r\n```", "4", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Regions) != 1 || spec.Regions[0].Name != "山地" ||
		len(spec.Places) != 1 || spec.Places[0].Name != "港" || spec.Places[0].Region != "" ||
		len(spec.Relations) != 1 || spec.Relations[0].To != "山地" ||
		len(spec.Factions) != 1 || spec.Factions[0].Name != "連合" ||
		len(spec.Uncertain) != 1 || spec.Uncertain[0] != "距離は不明" {
		t.Fatalf("unexpected spec %+v", spec)
	}
	spec, err = decodeSpec(`{"boundaryEpisodeIndex":"4","places":false}`, "4", 2)
	if err != nil || spec.Places == nil || len(spec.Places) != 0 {
		t.Fatalf("unexpected spec %+v, %v", spec, err)
	}
}

func TestDecodeSpecRejectsInvalidJSONOrBoundary(t *testing.T) {
	for _, test := range []struct {
		answer string
		want   error
	}{
		{"", errInvalidSpec},
		{strings.Repeat("x", 65<<10), errInvalidSpec},
		{"{", errInvalidSpec},
		{`{"boundaryEpisodeIndex":"4"} {}`, errInvalidSpec},
		{`{"boundaryEpisodeIndex":"3"}`, errSpecBoundary},
	} {
		if _, err := decodeSpec(test.answer, "4", 2); !errors.Is(err, test.want) {
			t.Fatalf("decodeSpec: %v, want %v", err, test.want)
		}
	}
}
