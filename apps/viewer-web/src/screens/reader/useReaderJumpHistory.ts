import { useCallback, useEffect, useRef, useState } from "react";
import { appendReaderJumpHistory, fetchReaderJumpHistory, type ReaderJumpLocation } from "../../features/reader/jumpHistory";
import type { EpisodeIndex } from "../../features/reader/types";

type Options = {
  novelId: string | null;
  episodeIndex: EpisodeIndex | null;
  hasStableEpisode: boolean;
  initialIllustrationMemoId?: string;
  error: string | null;
  getViewportPosition: () => number | null;
  openEpisode: (episodeIndex: EpisodeIndex, position: number | null) => boolean;
  selectedPosition: number | null;
  setNotice: (notice: string) => void;
};

export function useReaderJumpHistory({
  novelId, episodeIndex, initialIllustrationMemoId, hasStableEpisode, error, getViewportPosition, openEpisode, selectedPosition, setNotice
}: Options) {
  const [illustrationJump, setIllustrationJump] = useState(() =>
    initialIllustrationMemoId ? { novelId, episodeIndex, memoId: initialIllustrationMemoId } : null
  );
  const pending = useRef<{ novelId: string; from: ReaderJumpLocation; to: EpisodeIndex } | null>(null);
  const writes = useRef(Promise.resolve());
  const [jumpRevision, setJumpRevision] = useState(0);

  const jumpToEpisode = useCallback((to: EpisodeIndex, position = 0, memoId?: string) => {
    const fromPosition = hasStableEpisode ? getViewportPosition() ?? selectedPosition ?? 0 : null;
    if (!memoId && !illustrationJump && fromPosition !== null && to === episodeIndex && position === fromPosition) return true;

    if (!openEpisode(to, position)) return false;

    setIllustrationJump(memoId ? { novelId, episodeIndex: to, memoId } : null);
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
  }, [episodeIndex, getViewportPosition, hasStableEpisode, illustrationJump, novelId, openEpisode, selectedPosition]);

  const illustrationMemoId = selectedPosition === 0 && illustrationJump?.novelId === novelId && illustrationJump.episodeIndex === episodeIndex
    ? illustrationJump.memoId : undefined;
  useEffect(() => {
    if (!illustrationMemoId || error) setIllustrationJump(null);
  }, [illustrationMemoId, error]);
  const finishIllustrationJump = useCallback((samePage: boolean) => {
    if (samePage && pending.current?.from.episodeIndex === episodeIndex) pending.current = null;
    setIllustrationJump(null);
  }, [episodeIndex]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: a same-episode jump must commit even if the selected episode did not change.
  useEffect(() => {
    const jump = pending.current;
    if (!jump) return;
    if (jump.novelId !== novelId || jump.to !== episodeIndex || error) {
      pending.current = null;
      return;
    }
    if (!hasStableEpisode || illustrationMemoId) return;

    pending.current = null;
    // Keep this client's writes in jump order, even on a slow connection.
    writes.current = writes.current
      .then(() => appendReaderJumpHistory(jump.novelId, jump.from))
      .catch(() => setNotice("移動しましたが、移動履歴を保存できませんでした。"));
  }, [episodeIndex, error, hasStableEpisode, illustrationMemoId, jumpRevision, novelId, setNotice]);

  const loadJumpHistory = useCallback(async (id: string, signal: AbortSignal) => {
    await writes.current;
    return fetchReaderJumpHistory(id, signal);
  }, []);

  return { jumpToEpisode, jumpRevision, loadJumpHistory, illustrationMemoId, finishIllustrationJump };
}
