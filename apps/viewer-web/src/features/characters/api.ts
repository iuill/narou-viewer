import { requestJson } from "../../api/http";
import type { EpisodeIndex } from "../reader/types";
import type { CharacterSummaryResponse } from "./types";

export async function fetchCharacterSummary(novelId: string, upToEpisodeIndex: EpisodeIndex, signal?: AbortSignal): Promise<CharacterSummaryResponse> {
  return requestJson<CharacterSummaryResponse>(
    `/api/library/novels/${encodeURIComponent(novelId)}/characters?upToEpisodeIndex=${encodeURIComponent(upToEpisodeIndex)}`,
    { signal },
    "キャラクター一覧の取得に失敗しました。"
  );
}
