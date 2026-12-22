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

export type MemoEpisode = { episodeIndex: string; volumeId?: number; title: string };

// Episode IDs survive volume moves. Only the current TOC establishes their order.
export function memoTimeline(episodes: readonly MemoEpisode[], current: string | null) {
  const through = episodes.findIndex((ep) => ep.episodeIndex === current);
  const volumes = new Map<number, number>();
  const entries = new Map<string, { label: string; hiddenGroup?: string }>();
  episodes.forEach(({ episodeIndex, volumeId, title }, index) => {
    if (volumeId && !volumes.has(volumeId)) volumes.set(volumeId, volumes.size + 1);
    const volume = volumeId ? `第${volumes.get(volumeId)}巻` : "";
    const number = volume ? `${volume}・通算第${index + 1}話` : `第${index + 1}話`;
    const read = index <= through;
    entries.set(episodeIndex, {
      label: read && title ? `${number}　${title}` : number,
      hiddenGroup: read ? undefined : volume ? `${volume}のメモ` : "この先のメモ"
    });
  });
  function hiddenGroup(memo: Memo) {
    const from = memo.visibleFromEpisodeIndex;
    if (!from) return undefined;
    const entry = entries.get(from);
    return entry ? entry.hiddenGroup : "対象の話が見つからないメモ";
  }
  return { entries, hiddenGroup };
}
