import { requestJson } from "../../api/http";
import { fetchRuntimeStatus } from "../runtime/api";
import type { InitialData, NovelSummary, NovelsResponse } from "./types";
import type { RuntimeStatusResponse } from "../runtime/types";

export async function fetchLibraryNovels(signal?: AbortSignal): Promise<NovelSummary[]> {
  const response = await requestJson<NovelsResponse>("/api/library/novels", { signal }, "作品一覧の取得に失敗しました。");
  return response.novels;
}

export async function fetchInitialData(): Promise<InitialData> {
  let runtimeStatus: RuntimeStatusResponse;
  let novels: NovelSummary[];
  try {
    [runtimeStatus, novels] = await Promise.all([fetchRuntimeStatus(), fetchLibraryNovels()]);
  } catch {
    throw new Error("初期データの取得に失敗しました。");
  }

  return {
    runtimeStatus,
    novels
  };
}
