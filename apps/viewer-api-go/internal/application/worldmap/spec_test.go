package worldmap

import (
	"strings"
	"testing"
)

func TestDecodeSpecValidatesEvidenceAndReferences(t *testing.T) {
	const valid = `{"boundaryEpisodeIndex":"4","worldName":"","regions":[{"name":"山地","evidenceEpisodes":[1]}],"places":[{"name":"港","kind":"city","evidenceEpisodes":[2]}],"relations":[{"from":"港","to":"山地","type":"adjacent","confidence":"low"}],"factions":[{"name":"連合","territory":["港"]}],"uncertain":[]}`
	if _, err := decodeSpec(valid, "4", 2); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, answer string
	}{
		{"empty", ""},
		{"oversized", strings.Repeat(" ", 64<<10) + strings.Repeat("x", 65<<10)},
		{"malformed", "{"},
		{"trailing", valid + "{}"},
		{"wrong boundary", strings.Replace(valid, `"4"`, `"3"`, 1)},
		{"missing list", strings.Replace(valid, `,"uncertain":[]`, "", 1)},
		{"outside region evidence", strings.Replace(valid, "[1]", "[3]", 1)},
		{"unknown place kind", strings.Replace(valid, "city", "mountain", 1)},
		{"unknown relation target", strings.Replace(valid, `"to":"山地"`, `"to":"外海"`, 1)},
		{"unknown confidence", strings.Replace(valid, "low", "unknown", 1)},
		{"unnamed faction", strings.Replace(valid, "連合", "", 1)},
		{"unknown territory", strings.Replace(valid, `"territory":["港"]`, `"territory":["外海"]`, 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := decodeSpec(test.answer, "4", 2); err != errInvalidSpec {
				t.Fatalf("decodeSpec: %v", err)
			}
		})
	}
}
