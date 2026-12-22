import { useEffect, useState } from "react";
import { episodeIllustrationChangedEvent } from "../memos/illustrationEvents";
import { getIllustration, type Illustration } from "./api";

const emptyGallery: Illustration[] = [];

export function useEpisodeIllustration(novelId: string | null, episodeIndex: string | null) {
  const key = JSON.stringify([novelId, episodeIndex]);
  const [result, setResult] = useState<{ key: string; items: Illustration[] } | null>(null);
  useEffect(() => {
    if (!novelId || !episodeIndex) return;
    let controller = new AbortController();
    const refresh = () => {
      controller.abort();
      controller = new AbortController();
      const { signal } = controller;
      void getIllustration(novelId, episodeIndex, signal).then(
        ({ assetId, illustrations }) => {
          if (!signal.aborted) {
            const items = illustrations ?? (assetId ? [{ assetId, memoId: assetId }] : emptyGallery);
            setResult((current) =>
              current?.key === key && current.items.length === items.length &&
              current.items.every((item, i) => item.memoId === items[i].memoId && item.assetId === items[i].assetId && item.scene === items[i].scene &&
                item.position?.afterBlock === items[i].position?.afterBlock &&
                item.position?.beforeBreak === items[i].position?.beforeBreak && item.position?.contentEtag === items[i].position?.contentEtag)
                ? current
                : { key, items }
            );
          }
        },
        () => {
          // Finish a pending memo jump even offline, without dropping an already loaded gallery.
          if (!signal.aborted) setResult((current) => current?.key === key ? current : { key, items: emptyGallery });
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

  return { illustrations: result?.key === key ? result.items : emptyGallery, illustrationsLoaded: result?.key === key };
}
