import { useEffect, useState } from "react";
import { formatDate } from "../../shared/date";
import type { ReaderJumpEntry } from "./jumpHistory";
import type { EpisodeIndex } from "./types";

type Props = {
  novelId: string;
  load: (novelId: string, signal: AbortSignal) => Promise<ReaderJumpEntry[]>;
  episodeLabel: (episodeIndex: EpisodeIndex) => string;
  episodeTitle: (episodeIndex: EpisodeIndex) => string | null;
  onJump: (entry: ReaderJumpEntry) => void;
};

export function ReaderJumpHistory({ novelId, load, episodeLabel, episodeTitle, onJump }: Props) {
  const [entries, setEntries] = useState<ReaderJumpEntry[] | null>(null);
  const [error, setError] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    void load(novelId, signal).then(
      (result) => { if (!signal.aborted) setEntries(result); },
      () => { if (!signal.aborted) setError(true); }
    );
    return () => controller.abort();
  }, [load, novelId]);

  if (error) return <p role="alert">移動履歴を読み込めませんでした。閉じて開き直してください。</p>;
  if (entries === null) return <p role="status">移動履歴を読み込み中…</p>;
  if (entries.length === 0) return <p className="message">移動履歴はありません。</p>;
  return (
    <div className="toc-list">
      {entries.map((entry) => {
        const title = episodeTitle(entry.episodeIndex);
        return (
          <button
            className="reader-panel-list-item reader-toc-entry"
            disabled={title === null}
            key={`${entry.createdAt}-${entry.episodeIndex}-${entry.position}`}
            onClick={() => onJump(entry)}
            type="button"
          >
            <span className="reader-panel-list-item-meta reader-toc-index">{episodeLabel(entry.episodeIndex)}</span>
            <strong className="reader-panel-list-item-title">{title ?? "本文なし"}</strong>
            <span className="reader-panel-list-item-meta reader-toc-status">
              {entry.position === 0 ? "本文先頭" : `${entry.position + 1}文字目付近`}
            </span>
            <time className="reader-panel-list-item-meta" dateTime={entry.createdAt}>{formatDate(entry.createdAt)}</time>
          </button>
        );
      })}
    </div>
  );
}
