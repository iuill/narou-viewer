import { useCallback, useEffect, useRef, useState } from "react";
import { appendReaderJumpHistory, fetchReaderJumpHistory, type ReaderJumpLocation } from "../../features/reader/jumpHistory";
import type { EpisodeIndex } from "../../features/reader/types";

type Options = {
  novelId: string | null;
  episodeIndex: EpisodeIndex | null;
  hasStableEpisode: boolean;
  error: string | null;
  getViewportPosition: () => number | null;
  openEpisode: (episodeIndex: EpisodeIndex, position: number | null) => boolean;
  selectedPosition: number | null;
  setNotice: (notice: string) => void;
};

export function useReaderJumpHistory({
  novelId, episodeIndex, hasStableEpisode, error, getViewportPosition, openEpisode, selectedPosition, setNotice
}: Options) {
  const pending = useRef<{ novelId: string; from: ReaderJumpLocation; to: EpisodeIndex } | null>(null);
  const writes = useRef(Promise.resolve());
  const [jumpRevision, setJumpRevision] = useState(0);

  const jumpToEpisode = useCallback((to: EpisodeIndex, position = 0) => {
    const fromPosition = hasStableEpisode ? getViewportPosition() ?? selectedPosition ?? 0 : null;
    if (fromPosition !== null && to === episodeIndex && position === fromPosition) return true;

    if (!openEpisode(to, position)) return false;

    const previousJump = pending.current;
    if (novelId !== null && episodeIndex !== null && fromPosition !== null) {
      pending.current = { novelId, from: { episodeIndex, position: fromPosition }, to };
    } else if (previousJump && previousJump.novelId === novelId && previousJump.to === episodeIndex) {
      // No readable position yet in the intermediate episode. Keep the original departure.
      pending.current = { ...previousJump, to };
    } else {
      pending.current = null;
    }
    setJumpRevision((current) => current + 1);
    return true;
  }, [episodeIndex, getViewportPosition, hasStableEpisode, novelId, openEpisode, selectedPosition]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: a same-episode jump must commit even if the selected episode did not change.
  useEffect(() => {
    const jump = pending.current;
    if (!jump) return;
    if (jump.novelId !== novelId || jump.to !== episodeIndex || error) {
      pending.current = null;
      return;
    }
    if (!hasStableEpisode) return;

    pending.current = null;
    // Keep this client's writes in jump order, even on a slow connection.
    writes.current = writes.current
      .then(() => appendReaderJumpHistory(jump.novelId, jump.from))
      .catch(() => setNotice("移動しましたが、移動履歴を保存できませんでした。"));
  }, [episodeIndex, error, hasStableEpisode, jumpRevision, novelId, setNotice]);

  const loadJumpHistory = useCallback(async (id: string, signal: AbortSignal) => {
    await writes.current;
    return fetchReaderJumpHistory(id, signal);
  }, []);

  return { jumpToEpisode, jumpRevision, loadJumpHistory };
}
