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
  termsProcessedThrough: number;
  toolLimit: number;
};

export type WorldMapSession = {
  sessionId: string;
  boundaryEpisodeIndex: string;
  boundaryEpisodeNumber: number;
  status: "spec_running" | "prompt_running" | "prompt_ready" | "failed" | "interrupted";
  stylePreset: WorldMapStyle;
  spec?: {
    worldName: string;
    places: Array<{ name: string; region: string; evidenceEpisodes: number[] }>;
    regions: Array<{ name: string; evidenceEpisodes: number[] }>;
    relations: Array<{ from: string; to: string; type: string; detail: string; confidence: string }>;
    uncertain: string[];
  };
  prompts: { version: number; text: string }[];
  error?: string;
};

function path(novelId: string) {
  return `/api/library/novels/${encodeURIComponent(novelId)}/world-maps`;
}

export function previewWorldMap(novelId: string, current: string, includeCurrent: boolean, signal: AbortSignal) {
  const query = new URLSearchParams({ currentEpisodeIndex: current });
  if (includeCurrent) query.set("spoilerBoundaryEpisodeIndex", current);
  return requestJson<WorldMapPreview>(`${path(novelId)}/preview?${query}`, { signal }, "ネタバレ境界を確認できませんでした。");
}

export function listWorldMaps(novelId: string, signal: AbortSignal) {
  return requestJson<{ sessions: WorldMapSession[] }>(`${path(novelId)}/sessions`, { signal }, "生成履歴を取得できませんでした。");
}

export function getWorldMap(novelId: string, sessionId: string, signal: AbortSignal) {
  return requestJson<WorldMapSession>(`${path(novelId)}/sessions/${encodeURIComponent(sessionId)}`, { signal }, "生成状況を取得できませんでした。");
}

export function startWorldMap(novelId: string, current: string, boundary: string, stylePreset: WorldMapStyle, searchOnly: boolean) {
  return requestJson<WorldMapSession>(`${path(novelId)}/sessions`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ currentEpisodeIndex: current, spoilerBoundaryEpisodeIndex: boundary, stylePreset, searchOnly, mode: "prompt_only" })
  }, "地図用プロンプトの生成を開始できませんでした。");
}

export function saveWorldMapPrompt(novelId: string, sessionId: string, prompt: string, expectedVersion: number) {
  return requestJson<WorldMapSession>(`${path(novelId)}/sessions/${encodeURIComponent(sessionId)}/prompt`, {
    method: "PUT",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ prompt, expectedVersion })
  }, "プロンプトの版を保存できませんでした。");
}
