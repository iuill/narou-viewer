import type { ExtractionListRequest } from "../extraction/listPage";
import { requestJson } from "../../api/http";
import type { EpisodeIndex } from "../reader/types";
import type { TermsResponsePage } from "./types";

export async function fetchTerms(
  novelId: string,
  upToEpisodeIndex: EpisodeIndex,
  request: ExtractionListRequest, signal?: AbortSignal,
): Promise<TermsResponsePage> {
  const query = new URLSearchParams({ upToEpisodeIndex, category: request.category, page: String(request.page) });
  return requestJson<TermsResponsePage>(
    `/api/library/novels/${encodeURIComponent(novelId)}/terms?${query}`,
    { signal },
    "用語一覧の取得に失敗しました。",
  );
}
