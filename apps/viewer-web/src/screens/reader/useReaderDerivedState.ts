import { isTocEpisodeFetched } from "../../features/reader/tocEpisodeAvailability";
import { useCallback, useMemo } from "react";
import { memoAssetUrl } from "../../features/memos/api";
import { useEpisodeIllustration } from "../../features/illustration/useEpisodeIllustration";
import type { NovelSummary } from "../../features/library/types";
import { paginateItems } from "../../features/library/pagination";
import {
  canMoveReaderPage,
  getReaderEdgeTapPageMoveDirections,
  getReaderPageMoveDirections
} from "../../features/reader/gestureNavigation";
import { calculateImageViewerWidth } from "../../features/reader/imageViewer";
import {
  buildEpisodeDisplayLookup,
  buildEpisodeLabel,
  type EpisodeDisplayReference,
  formatEpisodeOrderLabel,
  formatEpisodeReferenceLabel,
  shouldUseFriendlyEpisodeLabels
} from "../../features/reader/episodeLabels";
import { createReadingStateKey } from "../../features/reader/readerStateKey";
import type { EpisodeIndex, EpisodeResponse, ReaderState, TocEpisode, TocResponse } from "../../features/reader/types";
import type { ReaderSyncConflict } from "../../hooks/useReaderState";
import type { ImageViewerState } from "../../ReaderImageViewer";
import { renderReaderDocumentHtml } from "../../readerDocument";
import type { ReadingMode } from "../../readerPreferences";

const TOC_PAGE_SIZE = 50;

type ScreenMode = "library" | "reader";

type UseReaderDerivedStateOptions = {
  currentNovel: NovelSummary | null;
  currentPageIndex: number;
  episode: EpisodeResponse | null;
  imageViewer: ImageViewerState | null;
  imageViewerZoomPercent: number;
  isEpisodeLayoutReady: boolean;
  isEpisodeLoading: boolean;
  isReaderModalOpen: boolean;
  readerState: ReaderState | null;
  readerSyncConflict: ReaderSyncConflict | null;
  readingMode: ReadingMode;
  reverseTapPageNavigation: boolean;
  screenMode: ScreenMode;
  selectedEpisodeIndex: EpisodeIndex | null;
  selectedNovelId: string | null;
  toc: TocResponse | null;
  tocPage: number;
  totalPages: number;
};

export function useReaderDerivedState({
  currentNovel,
  currentPageIndex,
  episode,
  imageViewer,
  imageViewerZoomPercent,
  isEpisodeLayoutReady,
  isEpisodeLoading,
  isReaderModalOpen,
  readerState,
  readerSyncConflict,
  readingMode,
  reverseTapPageNavigation,
  screenMode,
  selectedEpisodeIndex,
  selectedNovelId,
  toc,
  tocPage,
  totalPages
}: UseReaderDerivedStateOptions) {
  const imageViewerWidth = imageViewer ? calculateImageViewerWidth(imageViewer, imageViewerZoomPercent) : null;
  const { illustrations, illustrationsLoaded } = useEpisodeIllustration(
    screenMode === "reader" ? episode?.novelId ?? null : null,
    screenMode === "reader" ? episode?.episodeIndex ?? null : null
  );
  const illustrationUrls = useMemo(
    () => episode ? illustrations.map(({ assetId, memoId, position }) => ({ memoId, url: memoAssetUrl(episode.novelId, assetId), afterBlock: position?.afterBlock, beforeBreak: position?.beforeBreak })) : [],
    [episode, illustrations]
  );
  const renderedEpisodeHtml = useMemo(
    () =>
      episode
        ? renderReaderDocumentHtml(episode.readerDocument, {
            enableVisibilityFragments: readingMode === "vertical",
            illustrationUrls
          })
        : "",
    [episode, illustrationUrls, readingMode]
  );
  const tocPagination = useMemo(() => paginateItems(toc?.episodes ?? [], tocPage, TOC_PAGE_SIZE), [toc?.episodes, tocPage]);
  const visibleTocEpisodes = tocPagination.items;
  const pageMoveDirections = useMemo(() => getReaderPageMoveDirections(readingMode), [readingMode]);
  const edgeTapPageMoveDirections = useMemo(
    () => getReaderEdgeTapPageMoveDirections(pageMoveDirections, reverseTapPageNavigation),
    [pageMoveDirections, reverseTapPageNavigation]
  );
  const currentTocEpisodeIndex = useMemo(() => {
    if (!toc || selectedEpisodeIndex === null) {
      return -1;
    }

    return toc.episodes.findIndex((tocEpisode) => tocEpisode.episodeIndex === selectedEpisodeIndex);
  }, [selectedEpisodeIndex, toc]);
  const currentTocEpisode =
    currentTocEpisodeIndex >= 0 ? toc?.episodes[currentTocEpisodeIndex] ?? null : null;
  const previousEpisode = currentTocEpisodeIndex > 0 ? toc?.episodes[currentTocEpisodeIndex - 1] ?? null : null;
  const nextEpisode =
    currentTocEpisodeIndex >= 0 && currentTocEpisodeIndex < (toc?.episodes.length ?? 0) - 1
      ? toc?.episodes[currentTocEpisodeIndex + 1] ?? null
      : null;
  const hasUnlistedEpisodes =
    toc !== null && currentTocEpisodeIndex === toc.episodes.length - 1 && toc.totalEpisodes > toc.episodes.length;
  const canOpenPreviousEpisode = isTocEpisodeFetched(previousEpisode);
  const canOpenNextEpisode = isTocEpisodeFetched(nextEpisode);
  const readerForwardPageDirection = readingMode === "vertical" ? pageMoveDirections.previous : pageMoveDirections.next;
  const canMoveForwardReaderPage = canMoveReaderPage(currentPageIndex, totalPages, readerForwardPageDirection);
  const hasStableReaderEpisode =
    screenMode === "reader" &&
    episode !== null &&
    episode.novelId === selectedNovelId &&
    episode.episodeIndex === selectedEpisodeIndex &&
    !isEpisodeLoading &&
    isEpisodeLayoutReady;
  const canUseReaderPageActions = hasStableReaderEpisode && !isReaderModalOpen;
  const canUseNextPageButton = canUseReaderPageActions;
  const canUsePreviousPageButton = canUseReaderPageActions && canMoveReaderPage(
    currentPageIndex, totalPages, readerForwardPageDirection === 1 ? -1 : 1
  );
  const selectedTocPage = useMemo(
    () => (toc ? resolveTocPageForEpisode(toc.episodes, selectedEpisodeIndex) : 1),
    [selectedEpisodeIndex, toc]
  );
  const episodeDisplayLookup = useMemo(
    () => (toc ? buildEpisodeDisplayLookup(toc.episodes) : new Map<EpisodeIndex, EpisodeDisplayReference>()),
    [toc]
  );
  const formatCharacterSummaryEpisodeOrder = useCallback(
    (episodeIndex: string) => formatEpisodeOrderLabel(episodeIndex, episodeDisplayLookup),
    [episodeDisplayLookup]
  );
  const preferFriendlyEpisodeLabels = useMemo(
    () => shouldUseFriendlyEpisodeLabels(toc?.siteName ?? currentNovel?.siteName, toc?.tocUrl ?? currentNovel?.tocUrl, toc?.site ?? currentNovel?.site),
    [currentNovel?.site, currentNovel?.siteName, currentNovel?.tocUrl, toc?.site, toc?.siteName, toc?.tocUrl]
  );
  const savedReadingStateKey = createReadingStateKey(
    readerState?.novelId ?? null,
    readerState?.lastReadEpisodeIndex ?? null,
    readerState?.position ?? null
  );
  const readerSyncConflictServerState = readerSyncConflict?.serverState ?? null;
  const readerSyncConflictEpisodeLabel =
    readerSyncConflictServerState !== null && readerSyncConflictServerState.lastReadEpisodeIndex !== null
      ? formatEpisodeReferenceLabel(
          readerSyncConflictServerState.lastReadEpisodeIndex,
          episodeDisplayLookup,
          preferFriendlyEpisodeLabels
        )
      : null;
  const readerInfoEpisodeReferenceLabel =
    selectedEpisodeIndex !== null
      ? formatEpisodeReferenceLabel(selectedEpisodeIndex, episodeDisplayLookup, preferFriendlyEpisodeLabels)
      : "未取得";
  const readerInfoEpisodeTitle = episode ? buildEpisodeLabel(episode) : "未取得";
  const hasCurrentNovelToc = toc?.novelId === selectedNovelId;
  const readerLoadingEpisode =
    (hasCurrentNovelToc ? currentTocEpisode : null) ??
    (episode?.novelId === selectedNovelId && episode.episodeIndex === selectedEpisodeIndex ? episode : null);
  const readerLoadingEpisodeTitle = readerLoadingEpisode
    ? buildEpisodeLabel(readerLoadingEpisode)
    : selectedEpisodeIndex !== null
      ? `#${selectedEpisodeIndex}`
      : "未取得";
  const readerInfoPageLabel = totalPages > 0 ? `${currentPageIndex + 1} / ${totalPages}` : "未取得";
  const readerInfoSourceUrl = currentTocEpisode?.sourceUrl ?? episode?.sourceUrl ?? currentNovel?.tocUrl ?? null;

  return {
    canMoveForwardReaderPage,
    canOpenNextEpisode,
    canOpenPreviousEpisode,
    canUseNextPageButton,
    canUsePreviousPageButton,
    canUseReaderPageActions,
    currentTocEpisodeIndex,
    currentTocEpisode,
    edgeTapPageMoveDirections,
    episodeDisplayLookup,
    formatCharacterSummaryEpisodeOrder,
    hasStableReaderEpisode,
    hasUnlistedEpisodes,
    imageViewerWidth,
    nextEpisode,
    pageMoveDirections,
    preferFriendlyEpisodeLabels,
    previousEpisode,
    readerForwardPageDirection,
    readerInfoEpisodeReferenceLabel,
    readerInfoEpisodeTitle,
    readerInfoPageLabel,
    readerInfoSourceUrl,
    readerLoadingEpisodeTitle,
    readerSyncConflictEpisodeLabel,
    renderedEpisodeHtml,
    illustrations,
    illustrationsLoaded,
    illustrationUrls,
    savedReadingStateKey,
    selectedTocPage,
    tocPagination,
    visibleTocEpisodes
  };
}

function resolveTocPageForEpisode(episodes: TocEpisode[], episodeIndex: EpisodeIndex | null): number {
  if (episodeIndex === null) {
    return 1;
  }

  const tocEpisodeIndex = episodes.findIndex((tocEpisode) => tocEpisode.episodeIndex === episodeIndex);
  if (tocEpisodeIndex < 0) {
    return 1;
  }

  return Math.floor(tocEpisodeIndex / TOC_PAGE_SIZE) + 1;
}
