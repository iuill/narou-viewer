import { requestJson } from "../../api/http";

export type Memo = {
  id: string;
  title: string;
  body: string;
  updatedAt: string;
  version: number;
};

export type MemoList = { memos: Memo[]; memoCount: number; assetCount: number };
export type MemoDraft = Pick<Memo, "title" | "body"> & {
  source?: { kind: "episode_asset"; episodeIndex: number };
};
export type EpisodeMemoImage = { episodeIndex: string; imageUrl: string; caption: string };

function novelPath(novelId: string) {
  return `/api/library/novels/${encodeURIComponent(novelId)}`;
}

export function memoAssetUrl(novelId: string, id: string) {
  return `${novelPath(novelId)}/memo-assets/${encodeURIComponent(id)}`;
}

export function listMemos(novelId: string, signal?: AbortSignal) {
  return requestJson<MemoList>(`${novelPath(novelId)}/memos`, { signal }, "作品メモの取得に失敗しました。");
}

export function writeMemo(novelId: string, draft: MemoDraft, memo: Memo | null, method = memo ? "PUT" : "POST") {
  return requestJson<Memo>(
    `${novelPath(novelId)}/memos${memo ? `/${encodeURIComponent(memo.id)}` : ""}`,
    {
      method,
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ title: draft.title, body: draft.body, expectedVersion: memo?.version, source: memo ? undefined : draft.source })
    },
    "作品メモの保存に失敗しました。"
  );
}

export function reorderMemos(novelId: string, ids: string[]) {
  return requestJson<void>(
    `${novelPath(novelId)}/memos/order`,
    { method: "PUT", headers: { "content-type": "application/json" }, body: JSON.stringify({ memoIds: ids }) },
    "作品メモの並び替えに失敗しました。"
  );
}

export function uploadMemoAsset(novelId: string, file: File) {
  const body = new FormData();
  body.set("file", file);
  return requestJson<{ assetId: string }>(
    `${novelPath(novelId)}/memo-assets`,
    { method: "POST", body },
    "作品メモの画像をアップロードできませんでした。"
  );
}

export function copyEpisodeMemoAsset(novelId: string, { episodeIndex, imageUrl }: EpisodeMemoImage) {
  return requestJson<{ assetId: string }>(
    `${novelPath(novelId)}/memo-assets/from-episode-asset`,
    { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ episodeIndex, imageUrl }) },
    "本文画像を取り込めませんでした。"
  );
}
