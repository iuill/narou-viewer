import { mutateJson, requestJson } from "../../api/http";
import type { EpisodeIndex } from "./types";

export type ReaderJumpLocation = {
  episodeIndex: EpisodeIndex;
  position: number;
};

export type ReaderJumpEntry = ReaderJumpLocation & {
  createdAt: string;
};

const endpoint = "/api/reader/jump-history";

export async function fetchReaderJumpHistory(novelId: string, signal: AbortSignal): Promise<ReaderJumpEntry[]> {
  const result = await requestJson<{ entries: ReaderJumpEntry[] }>(
    `${endpoint}?novelId=${encodeURIComponent(novelId)}`,
    { cache: "no-store", signal },
    "移動履歴を読み込めませんでした。"
  );
  return result.entries;
}

export function appendReaderJumpHistory(novelId: string, location: ReaderJumpLocation): Promise<void> {
  return mutateJson(endpoint, { novelId, ...location }, "移動履歴を保存できませんでした。");
}
