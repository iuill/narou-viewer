import { type RefObject, useEffect, useState } from "react";
import { requestJson } from "./api/http";
import type { CharacterSummaryEntry } from "./features/characters/types";
import type { EpisodeIndex } from "./features/reader/types";
import type { TermsResponse } from "./features/terms/types";
import { ReaderFloatingPanel } from "./ReaderFloatingPanel";

const MAX_SELECTION_LOOKUP_LENGTH = 100;

type Match = { key: string; name: string; detail: string | null };
type LookupResult = { matches: Match[]; failed: boolean };

type Props = {
  boundary: EpisodeIndex | null;
  canAskAi: boolean;
  novelId: string;
  onAskAi: () => void;
  onClose: () => void;
  panelRef: RefObject<HTMLElement | null>;
  text: string;
};

type SelectionResponse = { characters: CharacterSummaryEntry[]; terms: TermsResponse["terms"] };

async function lookup(novelId: string, boundary: EpisodeIndex, text: string, signal: AbortSignal): Promise<LookupResult> {
  const response = await requestJson<SelectionResponse>(
    `/api/library/novels/${encodeURIComponent(novelId)}/selection-lookup`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ text, upToEpisodeIndex: boundary }),
      signal
    },
    "人物・用語の取得に失敗しました。"
  );
  return {
    failed: false,
    matches: [
      ...response.characters.map((character) => ({
        key: `character-${character.characterId}`,
        name: character.canonicalName,
        detail: [character.summary, character.appearance, character.personality].filter(Boolean).join("\n") || null
      })),
      ...response.terms.map((term) => ({ key: `term-${term.term}`, name: term.term, detail: term.description }))
    ]
  };
}

export function ReaderSelectionPanel({ boundary, canAskAi, novelId, onAskAi, onClose, panelRef, text }: Props) {
  const [result, setResult] = useState<LookupResult | null>(null);
  const isSelectionTooLong = Array.from(text).length > MAX_SELECTION_LOOKUP_LENGTH;
  useEffect(() => {
    if (boundary === null || isSelectionTooLong) {
      return;
    }
    const controller = new AbortController();
    setResult(null);
    void lookup(novelId, boundary, text, controller.signal).then(
      (next) => { if (!controller.signal.aborted) setResult(next); },
      () => { if (!controller.signal.aborted) setResult({ matches: [], failed: true }); }
    );
    return () => controller.abort();
  }, [boundary, isSelectionTooLong, novelId, text]);

  return (
    <ReaderFloatingPanel
      className="reader-selection-panel reader-overlay-panel--selection"
      onClose={onClose}
      ref={panelRef}
      title="選択したテキスト"
    >
      <p className="reader-panel-card reader-panel-card--compact">{text}</p>
      <button disabled={!canAskAi} onClick={onAskAi} type="button">読書AIに聞く</button>
      <div aria-live="polite">
        {isSelectionTooLong ? <p className="message">人物・用語を探すには、100文字以内を選択してください。</p> : null}
        {!isSelectionTooLong && boundary === null ? <p className="message">人物・用語情報を参照できる話がありません。</p> : null}
        {!isSelectionTooLong && boundary !== null && result === null ? <p className="message">人物・用語を確認中…</p> : null}
        {result?.failed ? <p className="message">一部またはすべての人物・用語情報を取得できませんでした。</p> : null}
        {result && !result.failed && result.matches.length === 0 ? (
          <p className="message">一致する人物・用語はありません。</p>
        ) : null}
        {result?.matches.map((match) => (
          <article className="reader-panel-card reader-panel-card--compact" key={match.key}>
            <strong>{match.name}</strong>
            <p>{match.detail ?? "概要はまだありません。"}</p>
          </article>
        ))}
      </div>
    </ReaderFloatingPanel>
  );
}
