import { useEffect, useState } from "react";
import { memoAssetUrl } from "../memos/api";
import { episodeIllustrationChangedEvent } from "../memos/illustrationEvents";
import { getIllustration } from "./api";

export function useEpisodeIllustration(novelId: string | null, episodeIndex: string | null) {
  const key = JSON.stringify([novelId, episodeIndex]);
  const [result, setResult] = useState<{ key: string; assetId?: string } | null>(null);
  useEffect(() => {
    if (!novelId || !episodeIndex) return;
    let controller = new AbortController();
    const refresh = () => {
      controller.abort();
      controller = new AbortController();
      const { signal } = controller;
      void getIllustration(novelId, episodeIndex, signal).then(
        ({ assetId }) => {
          if (!signal.aborted) setResult({ key, assetId });
        },
        () => {
          // Illustration lookup must never interrupt normal reading (including offline).
        }
      );
    };
    refresh();
    window.addEventListener(episodeIllustrationChangedEvent, refresh);
    window.addEventListener("focus", refresh);
    return () => {
      controller.abort();
      window.removeEventListener(episodeIllustrationChangedEvent, refresh);
      window.removeEventListener("focus", refresh);
    };
  }, [episodeIndex, key, novelId]);

  return novelId && result?.key === key && result.assetId ? memoAssetUrl(novelId, result.assetId) : null;
}
