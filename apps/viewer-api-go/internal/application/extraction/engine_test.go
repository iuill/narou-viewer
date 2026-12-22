package extraction

import (
	"encoding/json"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"strings"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/characters"
)

func TestExtractionPromptIncludesUnresolvedMentions(t *testing.T) {
	batch := core.Batch{
		EpisodeIndexes: []string{"20"},
		Chunks:         []core.Chunk{{EpisodeIndex: "20", Title: "正体", Text: "アリスが現れた。"}},
	}
	payload := core.BuildPromptPayload("novel-1", "20", nil, nil, batch, []characters.GeneratedUnresolvedMention{
		{Mention: "黒衣の男", EpisodeIndex: "10", Reason: "正体不明", CandidateIDs: []string{"char_a"}},
		{Mention: " ", EpisodeIndex: "11"},
	})
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	userPrompt := string(raw)
	if !strings.Contains(userPrompt, `"unresolvedMentions"`) || !strings.Contains(userPrompt, `"黒衣の男"`) || !strings.Contains(userPrompt, `"candidateIds"`) {
		t.Fatalf("prompt should re-inject persisted unresolved mentions: %s", userPrompt)
	}
	merged := core.MergeGeneratedUnresolvedMentions([]characters.GeneratedUnresolvedMention{{Mention: "黒衣の男", EpisodeIndex: "10"}}, []core.UnresolvedMention{
		{Mention: "黒衣の男", EpisodeIndex: "10", Reason: "重複"},
		{Mention: "白い影", EpisodeIndex: "12", Reason: "候補なし"},
	})
	if len(merged) != 2 || merged[1].Mention != "白い影" {
		t.Fatalf("unresolved mention merge should dedupe and append new values: %+v", merged)
	}
	filtered := core.FilterResolvedGeneratedUnresolvedMentions(merged, []characters.GeneratedCharacter{{
		CharacterID:   "char_shadow",
		CanonicalName: "白い影",
		Aliases:       []characters.GeneratedTextVersion{{Text: "白い影", EpisodeIndex: "12"}},
	}})
	if len(filtered) != 1 || filtered[0].Mention != "黒衣の男" {
		t.Fatalf("resolved unresolved mentions should be removed from the active set: %+v", filtered)
	}
	ambiguous := core.FilterResolvedGeneratedUnresolvedMentions([]characters.GeneratedUnresolvedMention{{Mention: "先生", EpisodeIndex: "20", CandidateIDs: []string{"char_a", "char_b"}}}, []characters.GeneratedCharacter{
		{CharacterID: "char_a", CanonicalName: "佐藤先生", Aliases: []characters.GeneratedTextVersion{{Text: "先生", EpisodeIndex: "1"}}},
		{CharacterID: "char_b", CanonicalName: "田中先生", Aliases: []characters.GeneratedTextVersion{{Text: "先生", EpisodeIndex: "1"}}},
	})
	if len(ambiguous) != 1 || ambiguous[0].Mention != "先生" {
		t.Fatalf("ambiguous unresolved mention should stay active: %+v", ambiguous)
	}
	resolvedAfterMerge := core.FilterResolvedGeneratedUnresolvedMentions([]characters.GeneratedUnresolvedMention{{Mention: "先生", EpisodeIndex: "20", CandidateIDs: []string{"char_a"}}}, []characters.GeneratedCharacter{
		{CharacterID: "char_a", CanonicalName: "佐藤先生", Aliases: []characters.GeneratedTextVersion{{Text: "先生", EpisodeIndex: "1"}}},
	})
	if len(resolvedAfterMerge) != 0 {
		t.Fatalf("unresolved mention should be removed only after it resolves to a unique candidate: %+v", resolvedAfterMerge)
	}

}

func TestExtractionMergeProposalRetiresMergedGeneratedID(t *testing.T) {
	allocator := characters.NewGeneratedCharacterIDAllocator("novel-merge-run", nil)
	generated, _ := applyExtractionDelta("novel-merge-run", nil, core.Delta{
		NewCharacters: []characters.GeneratedCharacter{
			{CanonicalName: "アリス", CanonicalEpisodeIndex: "1", FirstAppearanceEpisodeIndex: "1"},
			{CanonicalName: "謎の少女", CanonicalEpisodeIndex: "2", FirstAppearanceEpisodeIndex: "2"},
		},
	}, allocator)
	if len(generated) != 2 || generated[0].CharacterID == "" || generated[1].CharacterID == "" {
		t.Fatalf("new characters should receive stable ids: %+v", generated)
	}
	sourceID := generated[1].CharacterID
	targetID := generated[0].CharacterID
	generated, _ = applyExtractionDelta("novel-merge-run", generated, core.Delta{
		MergeProposals: []extractionMergeProposal{{
			SourceCharacterID: sourceID,
			TargetCharacterID: targetID,
			Confidence:        extractionMergeAutoApplyConfidence,
		}},
	}, allocator)
	state := generationStateFromAllocator(nil, allocator)
	if len(generated) != 1 || generated[0].CharacterID != targetID {
		t.Fatalf("merge proposal should leave only the representative character: %+v", generated)
	}
	if len(state.RetiredCharacterIDs) != 1 || state.RetiredCharacterIDs[0].CharacterID != sourceID || state.RetiredCharacterIDs[0].MergedInto != targetID {
		t.Fatalf("merged generated id should be retained as retired state: %+v", state.RetiredCharacterIDs)
	}
}

type extractionMergeProposal = core.MergeProposal

const extractionMergeAutoApplyConfidence = core.MergeAutoApplyConfidence

func applyExtractionDelta(novelID string, existing []characters.GeneratedCharacter, delta core.Delta, allocator *characters.GeneratedCharacterIDAllocator) ([]characters.GeneratedCharacter, int) {
	return core.ApplyDelta(novelID, existing, delta, allocator, nil)
}
