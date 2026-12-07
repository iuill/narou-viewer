import type { ExtractionListRequest } from "../extraction/listPage";
import { requestJson } from "../../api/http";
import type { EpisodeIndex } from "../reader/types";
import type { CharacterSummaryResponsePage } from "./types";

export async function fetchCharacterSummary(novelId: string, upToEpisodeIndex: EpisodeIndex, request: ExtractionListRequest, signal?: AbortSignal): Promise<CharacterSummaryResponsePage> {
  const query = new URLSearchParams({ upToEpisodeIndex, category: request.category, page: String(request.page) });
  return requestJson<CharacterSummaryResponsePage>(
    `/api/library/novels/${encodeURIComponent(novelId)}/characters?${query}`,
    { signal },
    "キャラクター一覧の取得に失敗しました。"
  );
}
