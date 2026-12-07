import { requestJson } from "../../api/http";
import type { EpisodeIndex } from "../reader/types";
import type { TermsResponse } from "./types";

export async function fetchTerms(
  novelId: string,
  upToEpisodeIndex: EpisodeIndex,
  signal?: AbortSignal,
): Promise<TermsResponse> {
  return requestJson<TermsResponse>(
    `/api/library/novels/${encodeURIComponent(novelId)}/terms?upToEpisodeIndex=${encodeURIComponent(upToEpisodeIndex)}`,
    { signal },
    "用語一覧の取得に失敗しました。",
  );
}
