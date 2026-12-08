import type { Memo } from "./api";

export type MemoSortOrder = "created-desc" | "created-asc" | "toc-asc" | "toc-desc";
export type MemoEpisodeLookup = ReadonlyMap<string, { order: number }>;

export function displayMemoTitle(title: string): string {
  return title.trim() ? title : "無題のメモ";
}

export function sortMemos(memos: readonly Memo[], sortOrder: MemoSortOrder, episodes?: MemoEpisodeLookup): Memo[] {
  return [...memos].sort((left, right) => {
    if (sortOrder === "toc-asc" || sortOrder === "toc-desc") {
      const leftOrder = episodes?.get(left.source?.episodeIndex ?? "")?.order;
      const rightOrder = episodes?.get(right.source?.episodeIndex ?? "")?.order;
      if (leftOrder === undefined && rightOrder !== undefined) return 1;
      if (rightOrder === undefined && leftOrder !== undefined) return -1;
      if (leftOrder !== undefined && rightOrder !== undefined && leftOrder !== rightOrder) {
        return sortOrder === "toc-asc" ? leftOrder - rightOrder : rightOrder - leftOrder;
      }
    }
    const createdOrder = Date.parse(left.createdAt) - Date.parse(right.createdAt);
    return sortOrder === "created-asc" ? createdOrder : -createdOrder;
  });
}
