import type { IllustrationPosition } from "../illustration/api";
import { apiFetch, readApiResponse, requestJson } from "../../api/http";

const MEMO_ASSET_MAX_MIB = 10;

export type Memo = {
  visibleFromEpisodeIndex?: string;
  id: string;
  title: string;
  body: string;
  createdAt: string;
  updatedAt: string;
  version: number;
  source?: { kind: string; episodeIndex: string | null; position?: IllustrationPosition; scene?: string; summary?: string };
};

export type MemoList = { memos: Memo[]; memoCount: number; assetCount: number };
export type MemoDraft = Pick<Memo, "title" | "body" | "visibleFromEpisodeIndex"> & {
  source?: { kind: "episode_asset"; episodeIndex: string };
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
      body: JSON.stringify({ title: draft.title, body: draft.body, visibleFromEpisodeIndex: draft.visibleFromEpisodeIndex ?? null, expectedVersion: memo?.version, source: memo ? undefined : draft.source })
    },
    "作品メモの保存に失敗しました。"
  );
}

export async function uploadMemoAsset(novelId: string, file: File) {
  if (file.size > MEMO_ASSET_MAX_MIB * 1024 * 1024) {
    throw new Error(`画像は1枚 ${MEMO_ASSET_MAX_MIB} MiB までです。画像を小さくしてからもう一度追加してください。`);
  }
  const body = new FormData();
  body.set("file", file);
  const response = await apiFetch(`${novelPath(novelId)}/memo-assets`, { method: "POST", body });
  if (response.status === 413) {
    throw new Error("画像がアップロードできるサイズの上限を超えています。画像を小さくしてからもう一度追加してください。");
  }
  return readApiResponse<{ assetId: string }>(
    response,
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

export type EpisodeReference = { id: string; sourceUrl: string };

function episodeReferencesPath(novelId: string, episodeIndex: string) {
  return `${novelPath(novelId)}/episodes/${encodeURIComponent(episodeIndex)}/references`;
}

export function listEpisodeReferences(novelId: string, episodeIndex: string, signal?: AbortSignal) {
  return requestJson<EpisodeReference[]>(
    episodeReferencesPath(novelId, episodeIndex),
    { signal },
    "この話の資料候補を取得できませんでした。"
  );
}

function episodeReferenceImageUrl(novelId: string, episodeIndex: string, id: string) {
  return `${episodeReferencesPath(novelId, episodeIndex)}/${encodeURIComponent(id)}`;
}

export async function fetchEpisodeReferenceImage(novelId: string, episodeIndex: string, id: string, signal: AbortSignal) {
  const response = await apiFetch(episodeReferenceImageUrl(novelId, episodeIndex, id), { signal });
  if (!response.ok) throw new Error("資料画像を読み込めませんでした。");
  const blob = await response.blob();
  return new File([blob], "reference", { type: blob.type });
}
