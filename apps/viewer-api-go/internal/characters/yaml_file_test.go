package characters

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestReadCharacterSequenceMatchesWholeDocument(t *testing.T) {
	stateDir := t.TempDir()
	path := filepath.Join(stateDir, "events.yaml")
	boundary := "2"
	header := characterEventsHeader{
		SchemaVersion: characterEventsSchemaVersion, NovelID: "synthetic",
		ProcessedUpToEpisodeIndex: &boundary,
		EpisodeEtags:              []episodeEtag{{EpisodeIndex: "2", ContentEtag: "fixture"}},
	}
	want := []characterEventRecord{
		{CharacterID: "first", Facts: []characterFact{{Kind: "summary", Text: "line 1\n- character_id: not a record\n\n"}}},
		{CharacterID: "second", Mentions: []characterMention{{Text: "synthetic", EpisodeIndex: "2", Count: 3}}},
	}
	if err := writeCharacterYAMLAtomic(path, header, want); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var whole characterEventsDocument
	if err := yaml.Unmarshal(raw, &whole); err != nil {
		t.Fatal(err)
	}
	for _, keep := range []bool{true, false} {
		var got characterEventsHeader
		records, _, matched, err := decodeCharacterSequence[characterEventRecord](bufio.NewReader(bytes.NewReader(raw)), CharacterEventsSchemaContract, keep, &got)
		if err != nil || !matched || !reflect.DeepEqual(got, whole.characterEventsHeader) {
			t.Fatalf("keep=%t, matched=%t, header=%+v, error=%v", keep, matched, got, err)
		}
		if (keep && !reflect.DeepEqual(records, whole.Characters)) || (!keep && len(records) != 0) {
			t.Fatalf("keep=%t, unexpected records %#v", keep, records)
		}
	}
}

func TestReadCharacterMetadataRejectsBrokenRecord(t *testing.T) {
	for _, raw := range []string{
		"schema_version: 1\nprocessed_up_to_episode_index: '2'\ncharacters:\n- character_id: broken\n  mentions: not-a-sequence\n",
		"schema_version: 1\n\"characters\": []\ncharacters:\n- character_id: duplicate\n",
	} {
		path := filepath.Join(t.TempDir(), "events.yaml")
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		var doc characterEventsDocument
		if ok, _, err := readCharacterEvents(path, &doc, false); ok || err == nil {
			t.Fatalf("invalid record returned ok=%t, error=%v", ok, err)
		}
	}
}

func TestCharacterSequenceReadsLongLinesAndFallsBackForCrossRecordAliases(t *testing.T) {
	long := strings.Repeat("合成", 2000)
	header := "schema_version: 1\ncharacters:\n"
	first := "- character_id: first\n  canonical_name: &name {text: " + long + ", episode_index: '2'}\n"
	second := "- character_id: second\n  canonical_name: *name\n"
	path := filepath.Join(t.TempDir(), "events.yaml")
	for _, step := range []struct {
		raw   string
		count int
	}{{header + first, 1}, {header + first + second, 2}} {
		if err := os.WriteFile(path, []byte(step.raw), 0o600); err != nil {
			t.Fatal(err)
		}
		var doc characterEventsDocument
		if ok, _, err := readCharacterEventsIfExists(path, &doc); err != nil || !ok || len(doc.Characters) != step.count || doc.Characters[step.count-1].CanonicalName.Text != long {
			t.Fatalf("expected %d records and a complete name, got %d records, ok=%t err=%v", step.count, len(doc.Characters), ok, err)
		}
	}
}

func TestCharacterYAMLSequenceRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.yaml")
	boundary := "5000"
	header := characterEventsHeader{
		SchemaVersion:             characterEventsSchemaVersion,
		NovelID:                   "synthetic",
		ProcessedUpToEpisodeIndex: &boundary,
		NextCharacterOrdinal:      3,
		IdentityMergeEvents:       []identityMergeEvent{{SourceCharacterID: "one", TargetCharacterID: "two", EffectiveEpisodeIndex: boundary}},
		EpisodeEtags:              []episodeEtag{{EpisodeIndex: "1", ContentEtag: "fixture"}},
	}
	records := []characterEventRecord{
		{
			CharacterID:   "one",
			CanonicalName: textVersion{Text: "実験役: #1", EpisodeIndex: "1"},
			Facts:         []characterFact{{Kind: "summary", Text: "先頭行\n---\n...\n末尾行\n\n", EpisodeIndex: "1"}},
			Mentions:      []characterMention{{Text: "実験役", EpisodeIndex: "1", Count: 2}},
		},
		{CharacterID: "two", CanonicalName: textVersion{Text: "実験役: #2", EpisodeIndex: boundary}},
	}
	for _, tc := range []struct {
		name    string
		records []characterEventRecord
	}{
		{name: "multiple records", records: records},
		{name: "empty", records: []characterEventRecord{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := writeCharacterYAMLAtomic(path, header, tc.records); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			// Compare to the previous whole-document encoding (including the
			// nil-to-empty behavior of YAML collection fields).
			oldRaw, err := yaml.Marshal(characterEventsDocument{characterEventsHeader: header, Characters: tc.records})
			if err != nil {
				t.Fatal(err)
			}
			var want characterEventsDocument
			if err := yaml.Unmarshal(oldRaw, &want); err != nil {
				t.Fatal(err)
			}
			decoder := yaml.NewDecoder(bytes.NewReader(raw))
			decoder.KnownFields(true)
			var got characterEventsDocument
			if err := decoder.Decode(&got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("streamed document = %#v, want %#v", got, want)
			}
			if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
				t.Fatalf("expected one YAML document, got %v", err)
			}
			if len(tc.records) == 0 && !bytes.Contains(raw, []byte("characters: []\n")) {
				t.Fatal("empty character sequence was not written explicitly")
			}
		})
	}
}

func TestCharacterYAMLFragmentsPreserveTrailingBlockScalar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "characters.yaml")
	header := struct {
		Note string `yaml:"note"`
	}{Note: "header\n\n"}
	records := []string{"first\n\n", "second..."}
	if err := writeCharacterYAMLAtomic(path, header, records); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Note       string   `yaml:"note"`
		Characters []string `yaml:"characters"`
	}
	if ok, err := readYAMLIfExists(path, &got); !ok || err != nil {
		t.Fatalf("could not read written YAML: %v", err)
	}
	if got.Note != header.Note || !reflect.DeepEqual(got.Characters, records) {
		t.Fatalf("written YAML lost scalar data: %#v", got)
	}
}
