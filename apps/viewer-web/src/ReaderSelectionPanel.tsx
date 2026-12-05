import { type RefObject, useEffect, useState } from "react";
import { fetchCharacterSummary } from "./features/characters/api";
import type { EpisodeIndex } from "./features/reader/types";
import { fetchTerms } from "./features/terms/api";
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

function normalizeName(name: string) {
  return name.normalize("NFKC").trim().toLowerCase();
}

async function lookup(novelId: string, boundary: EpisodeIndex, text: string): Promise<LookupResult> {
  const name = normalizeName(text);
  const [characters, terms] = await Promise.allSettled([
    fetchCharacterSummary(novelId, boundary),
    fetchTerms(novelId, boundary)
  ]);
  const matches: Match[] = [];
  if (characters.status === "fulfilled" && characters.value.status !== "not_generated") {
    for (const character of characters.value.characters) {
      if ([character.canonicalName, character.fullName, ...character.aliases].some(
        (candidate) => candidate !== null && normalizeName(candidate) === name
      )) {
        matches.push({
          key: `character-${character.characterId}`,
          name: character.canonicalName,
          detail: [character.summary, character.appearance, character.personality].filter(Boolean).join("\n") || null
        });
      }
    }
  }
  if (terms.status === "fulfilled" && terms.value.status !== "not_generated") {
    for (const term of terms.value.terms) {
      if (normalizeName(term.term) === name) {
        matches.push({ key: `term-${term.term}`, name: term.term, detail: term.description });
      }
    }
  }
  return { matches, failed: characters.status === "rejected" || terms.status === "rejected" };
}

export function ReaderSelectionPanel({ boundary, canAskAi, novelId, onAskAi, onClose, panelRef, text }: Props) {
  const [result, setResult] = useState<LookupResult | null>(null);
  const isSelectionTooLong = Array.from(text).length > MAX_SELECTION_LOOKUP_LENGTH;
  useEffect(() => {
    if (boundary === null || isSelectionTooLong) {
      return;
    }
    let active = true;
    void lookup(novelId, boundary, text).then((next) => {
      if (active) {
        setResult(next);
      }
    });
    return () => {
      active = false;
    };
  }, [boundary, isSelectionTooLong, novelId, text]);

  useEffect(() => {
    panelRef.current?.querySelector<HTMLButtonElement>(".reader-overlay-panel-close")?.focus({ preventScroll: true });
  }, [panelRef]);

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
        {!isSelectionTooLong && boundary === null ? <p className="message">人物・用語一覧の参照対象となる話がありません。</p> : null}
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
