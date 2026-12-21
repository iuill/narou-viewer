import type { Memo } from "../memos/api";
import { requestJson } from "../../api/http";

export const worldMapStyles = {
  parchment: "古地図・羊皮紙風",
  fantasy: "ファンタジー小説の見返し地図風",
  atlas: "地図帳風",
  watercolor: "水彩"
} as const;

export type WorldMapStyle = keyof typeof worldMapStyles;

export type WorldMapPreview = {
  boundaryEpisodeIndex: string;
  boundaryEpisodeNumber: number;
  termsReady: boolean;
  termsStatusUnknown?: boolean;
  termsProcessedThrough: number;
  toolLimit: number;
  textModel?: string;
  imageModel?: string;
};

export type WorldMapCandidate = {
  candidateId: string;
  status: "pending" | "ready" | "failed" | "interrupted" | "canceled";
  promptVersion: number;
};

export type WorldMapSession = {
  sessionId: string;
  boundaryEpisodeIndex: string;
  boundaryEpisodeNumber: number;
  status: "spec_running" | "prompt_running" | "prompt_ready" | "images_running" | "ready" | "failed" | "interrupted" | "canceled";
  stylePreset: WorldMapStyle;
  spec?: {
    worldName: string;
    places: Array<{ name: string; region: string; evidenceEpisodes: number[] }>;
    regions: Array<{ name: string; evidenceEpisodes: number[] }>;
    relations: Array<{ from: string; to: string; type: string; detail: string; confidence: string }>;
    uncertain: string[];
  };
  prompts: { version: number; text: string }[];
  candidates?: WorldMapCandidate[];
  error?: string;
};

function path(novelId: string) {
  return `/api/library/novels/${encodeURIComponent(novelId)}/world-maps`;
}

export function previewWorldMap(novelId: string, current: string, includeCurrent: boolean, signal: AbortSignal, boundary?: string) {
  const query = new URLSearchParams({ currentEpisodeIndex: current });
  if (boundary) query.set("spoilerBoundaryEpisodeIndex", boundary);
  else if (includeCurrent) query.set("spoilerBoundaryEpisodeIndex", current);
  return requestJson<WorldMapPreview>(`${path(novelId)}/preview?${query}`, { signal }, "ネタバレ境界を確認できませんでした。");
}

export type WorldMapImagePricing = { imageModel?: string; imageCostMinUsd?: number; imageCostMaxUsd?: number };

export function getWorldMapImagePricing(novelId: string, signal: AbortSignal) {
  return requestJson<WorldMapImagePricing>(`${path(novelId)}/image-pricing`, { signal }, "画像料金の目安を取得できませんでした。");
}

export function listWorldMaps(novelId: string, signal: AbortSignal) {
  return requestJson<{ sessions: WorldMapSession[] }>(`${path(novelId)}/sessions`, { signal }, "生成履歴を取得できませんでした。");
}

export function getWorldMap(novelId: string, sessionId: string, signal: AbortSignal) {
  return requestJson<WorldMapSession>(`${path(novelId)}/sessions/${encodeURIComponent(sessionId)}`, { signal }, "生成状況を取得できませんでした。");
}

export function startWorldMap(novelId: string, current: string, boundary: string, stylePreset: WorldMapStyle, searchOnly: boolean, candidateCount?: number) {
  return requestJson<WorldMapSession>(`${path(novelId)}/sessions`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ currentEpisodeIndex: current, spoilerBoundaryEpisodeIndex: boundary, stylePreset, searchOnly, candidateCount, mode: candidateCount ? "full" : "prompt_only" })
  }, "地図用プロンプトの生成を開始できませんでした。");
}

export function saveWorldMapPrompt(novelId: string, sessionId: string, prompt: string, expectedVersion: number) {
  return requestJson<WorldMapSession>(`${path(novelId)}/sessions/${encodeURIComponent(sessionId)}/prompt`, {
    method: "PUT",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ prompt, expectedVersion })
  }, "プロンプトの版を保存できませんでした。");
}

export function candidateImageUrl(novelId: string, sessionId: string, candidateId: string) {
  return `${path(novelId)}/sessions/${encodeURIComponent(sessionId)}/candidates/${encodeURIComponent(candidateId)}/image`;
}

export function startWorldMapCandidates(novelId: string, sessionId: string, count: number, promptVersion: number) {
  return postWorldMap<WorldMapSession>(novelId, sessionId, "candidates", { count, promptVersion }, "画像生成を開始できませんでした。");
}

export function adoptWorldMapCandidate(novelId: string, sessionId: string, candidateId: string, memo: Memo | null, includePlaces: boolean) {
  return postWorldMap<Memo>(novelId, sessionId, `candidates/${encodeURIComponent(candidateId)}/adopt`,
    { memoId: memo?.id, expectedVersion: memo?.version, includePlaces }, "メモに画像を追加できませんでした。");
}

export function cancelWorldMap(novelId: string, sessionId: string) {
  return postWorldMap<WorldMapSession>(novelId, sessionId, "cancel", {}, "実行を停止できませんでした。");
}

export function deleteWorldMap(novelId: string, sessionId: string) {
  return requestJson<void>(`${path(novelId)}/sessions/${encodeURIComponent(sessionId)}`,
    { method: "DELETE" }, "生成履歴を削除できませんでした。");
}

function postWorldMap<T>(novelId: string, sessionId: string, action: string, data: object, error: string) {
  return requestJson<T>(`${path(novelId)}/sessions/${encodeURIComponent(sessionId)}/${action}`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(data)
  }, error);
}
