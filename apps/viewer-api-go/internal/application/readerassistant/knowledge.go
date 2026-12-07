package readerassistant

import (
	"errors"
	"unicode/utf8"

	"narou-viewer/apps/viewer-api-go/internal/application/storyknowledge"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/listpage"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

const (
	characterListLimit = 20
	termListLimit      = 30
	knowledgeNameLimit = 120
)

func knowledgeListParameters() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}
}

func knowledgeLookupParameters(description string) map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{
		"name": map[string]any{"type": "string", "description": description, "minLength": 1, "maxLength": knowledgeNameLimit},
	}, "required": []string{"name"}, "additionalProperties": false}
}

func (s *Service) executeKnowledgeTool(scope readerAssistantContext, tool string, args map[string]any) readerAssistantToolResult {
	lookup := tool == "lookup_character" || tool == "lookup_term"
	boundary := scope.spoilerBoundaryEpisodeIndex()
	var result map[string]any
	if lookup {
		text, ok := args["name"].(string)
		if !ok || len(args) != 1 || utf8.RuneCountInString(text) > knowledgeNameLimit {
			return readerAssistantToolRecovery(tool, errors.New("name に1〜120文字の作中の名前を指定してください。"))
		}
		if extractiondb.LookupName(text) == "" {
			return readerAssistantToolRecovery(tool, errors.New("name に空白だけでない作中の名前を指定してください。"))
		}
		if tool == "lookup_character" {
			found, err := storyknowledge.LookupCharacterAt(s.stateDir, scope.NovelID, scope.TocEpisodes, boundary, text)
			result = characterKnowledgeResult(found, err, true, len(found.Characters))
		} else {
			found, err := storyknowledge.LookupTermAt(s.stateDir, scope.NovelID, scope.TocEpisodes, boundary, text)
			result = termKnowledgeResult(found, err, true, len(found.Terms))
		}
	} else {
		if len(args) != 0 {
			return readerAssistantToolRecovery(tool, errors.New("一覧ツールは引数を受け取りません。名前の指定には lookup_character または lookup_term を使ってください。"))
		}
		if tool == "list_characters" {
			result = s.listCharactersResult(scope.NovelID, boundary, scope.TocEpisodes)
		} else {
			result = s.listTermsResult(scope.NovelID, boundary, scope.TocEpisodes)
		}
	}
	return readerAssistantToolResult{Name: tool, Result: result}
}

func (s *Service) listCharactersResult(novelID, boundary string, toc []library.TocEpisodeSummary) map[string]any {
	data, err := storyknowledge.CharacterPageAt(s.stateDir, novelID, boundary, toc, listpage.Request{Limit: characterListLimit})
	return characterKnowledgeResult(data.SummaryResponse, err, false, data.Page.TotalCount)
}

func (s *Service) listTermsResult(novelID, boundary string, toc []library.TocEpisodeSummary) map[string]any {
	data, err := storyknowledge.TermPageAt(s.stateDir, novelID, boundary, toc, listpage.Request{Limit: termListLimit})
	return termKnowledgeResult(data.TermsResponse, err, false, data.Page.TotalCount)
}

func characterKnowledgeResult(data characters.SummaryResponse, err error, lookup bool, count int) map[string]any {
	return knowledgeResult(data.Status, data.ProcessedUpToEpisodeIndex, err, data.Characters, "characters", "lookup_character", characterListLimit, count, lookup, func(c characters.Character) map[string]any {
		item := map[string]any{"canonicalName": c.CanonicalName, "aliases": c.Aliases, "summary": c.Summary}
		if lookup {
			item["fullName"] = c.FullName
			item["firstAppearanceEpisodeIndex"] = c.FirstAppearanceEpisodeIndex
		}
		return item
	})
}

func termKnowledgeResult(data terms.TermsResponse, err error, lookup bool, count int) map[string]any {
	return knowledgeResult(data.Status, data.ProcessedUpToEpisodeIndex, err, data.Terms, "terms", "lookup_term", termListLimit, count, lookup, func(term terms.Term) map[string]any {
		return map[string]any{"term": term.Term, "reading": term.Reading, "category": term.Category, "description": term.Description}
	})
}

func knowledgeResult[T any](status string, frontier *string, readErr error, values []T, key, lookupTool string, limit, count int, lookup bool, project func(T) map[string]any) map[string]any {
	if readErr != nil {
		status, frontier, values, count = "unavailable", nil, nil, 0
	} else if status == "" {
		status = "not_generated"
	}
	returned := min(len(values), limit)
	items := make([]map[string]any, 0, returned)
	for _, v := range values[:returned] {
		items = append(items, project(v))
	}
	result := map[string]any{
		"status": status, "processedUpToEpisodeIndex": frontier,
		"totalCount": count, "returnedCount": returned, "truncated": count > returned, key: items,
	}
	fallback := func(tool, hint string) { result["fallbackTool"] = tool; result["fallbackHint"] = hint }
	switch status {
	case "unavailable":
		fallback("search_full_text", "生成情報を読み込めませんでした。既読範囲の本文を検索してください。")
	case "not_generated":
		fallback("search_full_text", "この境界で参照できる生成情報はありません。既読範囲の本文を検索してください。")
	case "partial":
		fallback("search_full_text", "生成結果は処理済みの話までです。未処理の既読範囲は本文を検索してください。")
	}
	if lookup && (status == "ready" || status == "partial") {
		switch {
		case count == 0:
			result["matchStatus"] = "not_found"
			fallback("search_full_text", "参照できる生成情報には一致しません。作品に存在しないとは限らないので、既読範囲の本文を検索してください。")
		case count == 1:
			result["matchStatus"] = "found"
		default:
			result["matchStatus"] = "ambiguous"
		}
	} else if !lookup && count > returned {
		if status == "partial" {
			fallback("search_full_text", "生成結果は処理済みの話までです。未処理の既読範囲は本文を検索してください。生成済みの範囲でも一覧は先頭分だけなので、特定の名前は "+lookupTool+" で探せます。")
		} else {
			fallback(lookupTool, "一覧は先頭分だけです。特定の名前は完全一致ツールで探し、必要に応じて既読範囲の本文を検索してください。")
		}
	}
	return result
}
