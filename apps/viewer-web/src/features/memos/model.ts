import type { TocEpisode } from "../reader/types";
import type { Memo } from "./api";

export type MemoSortOrder = "created-desc" | "created-asc";

export function displayMemoTitle(title: string): string {
  return title.trim() ? title : "無題のメモ";
}

export function sortMemos(memos: readonly Memo[], sortOrder: MemoSortOrder): Memo[] {
  return [...memos].sort((left, right) => {
    const createdOrder = Date.parse(left.createdAt) - Date.parse(right.createdAt);
    return sortOrder === "created-asc" ? createdOrder : -createdOrder;
  });
}

export type MemoEpisode = Pick<TocEpisode, "episodeIndex" | "title" | "volumeId" | "chapter">;

// Episode IDs survive volume moves. Only the current TOC establishes their order.
export function memoTimeline(episodes: readonly MemoEpisode[] | undefined, current: string | null) {
  const through = episodes?.findIndex((ep) => ep.episodeIndex === current) ?? -1;
  const groups = new Map<string, string>();
  const entries = new Map<string, { label: string; volume?: { id: number; name: string }; volumeLabel?: string; hiddenGroup?: string }>();
  episodes?.forEach(({ episodeIndex, volumeId, chapter, title }, index) => {
    const volume = volumeId ? chapter?.trim() || "巻名未設定" : "";
    const number = volume ? `通算第${index + 1}話・${volume}` : `第${index + 1}話`;
    const read = index <= through;
    const group = volumeId ? `volume-${volumeId}` : "future";
    if (!read) groups.set(group, volume ? `${volume} のメモ` : "この先のメモ");
    entries.set(episodeIndex, {
      volume: volumeId ? { id: volumeId, name: volume } : undefined,
      volumeLabel: volumeId ? number : undefined,
      label: read && title ? `${number}　${title}` : number,
      hiddenGroup: read ? undefined : group
    });
  });
  const unknown = episodes ? "missing" : "unavailable";
  groups.set(unknown, episodes ? "対象の話が見つからないメモ" : "目次未取得のため表示開始が不明なメモ");
  function hiddenGroup(memo: Memo) {
    const from = memo.visibleFromEpisodeIndex;
    if (!from) return undefined;
    const entry = entries.get(from);
    return entry ? entry.hiddenGroup : unknown;
  }
  // Keep the stored title untouched so a volume move or rename is reflected on the next read.
  function titleFor({ title, source }: Memo) {
    if (!source?.episodeIndex || !source.scene) return title;
    const volume = entries.get(source.episodeIndex)?.volumeLabel;
    if (!volume) return title;
    const kind = source.kind === "episode_illustration" ? "AI挿絵" : source.kind === "episode_recap" ? "振り返り" : null;
    if (!kind || !/^第[0-9]+話の/.test(title)) return title;
    const generated = `${kind} — ${source.scene}`;
    return title.replace(/^第[0-9]+話の/, "") === generated ? `${generated}（${volume}）` : title;
  }
  function volumeFor(memo: Memo) {
    const episode = memo.visibleFromEpisodeIndex ?? memo.source?.episodeIndex;
    return episode ? entries.get(episode)?.volume : undefined;
  }
  return { entries, groups, hiddenGroup, titleFor, volumeFor };
}
