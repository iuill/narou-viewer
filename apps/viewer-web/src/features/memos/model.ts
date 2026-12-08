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
