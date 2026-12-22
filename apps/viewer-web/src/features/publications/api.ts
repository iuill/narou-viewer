import { apiFetch, createApiResponseErrorFromResponse, requestJson } from "../../api/http";
import type {
  NovelPublicationsResponse,
  PublicationDisplayCoverRequest,
  PublicationEntryRequest
} from "./types";

export function fetchNovelPublications(novelId: string): Promise<NovelPublicationsResponse> {
  return requestJson<NovelPublicationsResponse>(
    `/api/library/novels/${encodeURIComponent(novelId)}/publications`,
    undefined,
    "書籍情報の取得に失敗しました。"
  );
}

export function createPublicationEntry(
  novelId: string,
  body: PublicationEntryRequest
): Promise<NovelPublicationsResponse> {
  return requestJson<NovelPublicationsResponse>(
    `/api/library/novels/${encodeURIComponent(novelId)}/publications/entries`,
    {
      method: "POST",
      headers: {
        "content-type": "application/json"
      },
      body: JSON.stringify(body)
    },
    "書籍情報の保存に失敗しました。"
  );
}

export function putPublicationEntry(
  novelId: string,
  entryId: string,
  body: PublicationEntryRequest
): Promise<NovelPublicationsResponse> {
  return requestJson<NovelPublicationsResponse>(
    `/api/library/novels/${encodeURIComponent(novelId)}/publications/entries/${encodeURIComponent(entryId)}`,
    {
      method: "PUT",
      headers: {
        "content-type": "application/json"
      },
      body: JSON.stringify(body)
    },
    "書籍情報の保存に失敗しました。"
  );
}

export function putDisplayTitle(novelId: string, displayTitle: string) {
  return requestJson<NovelPublicationsResponse>(
    `/api/library/novels/${encodeURIComponent(novelId)}/publications/display-title`,
    { method: "PUT", headers: { "content-type": "application/json" }, body: JSON.stringify({ displayTitle }) },
    "表示タイトルの保存に失敗しました。"
  );
}

export function putPublicationDisplayCover(
  novelId: string,
  body: PublicationDisplayCoverRequest
): Promise<NovelPublicationsResponse> {
  return requestJson<NovelPublicationsResponse>(
    `/api/library/novels/${encodeURIComponent(novelId)}/publications/display-cover`,
    {
      method: "PUT",
      headers: {
        "content-type": "application/json"
      },
      body: JSON.stringify(body)
    },
    "一覧表紙の保存に失敗しました。"
  );
}

const coversEndpoint = "/api/library/publication-covers";

export function fetchCoverISBNs() {
  return requestJson<{ isbns: string[] }>(coversEndpoint, undefined, "表紙の更新対象を確認できませんでした。");
}

export function refreshCover(isbn13: string) {
  return requestJson<{ updated: number }>(
    coversEndpoint,
    { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ isbn13 }) },
    "表紙を更新できませんでした。"
  );
}

export function saveManualCover(novelId: string, kind: PublicationEntryRequest["kind"], entryId: string, image: Blob | null) {
  const query = new URLSearchParams({ kind: kind ?? "", entryId });
  return requestJson<NovelPublicationsResponse>(
    `/api/library/novels/${encodeURIComponent(novelId)}/publications/manual-cover?${query}`,
    image ? { method: "PUT", body: image } : { method: "DELETE" },
    "手動表紙を保存できませんでした。"
  );
}

export async function generateCoverArt(novelId: string, prompt: string, useOpening: boolean) {
  const response = await apiFetch(`/api/library/novels/${encodeURIComponent(novelId)}/publications/cover-preview`, {
    method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ prompt, useOpening })
  });
  if (!response.ok) throw await createApiResponseErrorFromResponse(response, "表紙を生成できませんでした。");
  return response.blob();
}
