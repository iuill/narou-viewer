package characters

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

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
