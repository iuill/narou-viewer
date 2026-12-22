import { resolveVolumeBoundary } from "../../features/reader/SpoilerBoundaryControl";
import { formatBoundaryLabel } from "../../features/reader/episodeLabels";
import { resolveReaderBottomButtons, type ReaderBottomButton } from "../../features/reader/bottomButtons";
import { type Dispatch, type SetStateAction, useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { ApiClientUpdateRequiredEventDetail } from "../../api/contract";
import type { NovelSummary } from "../../features/library/types";
import { useReaderSession } from "../../features/reader/useReaderSession";
import { useReaderSessionCommands } from "../../features/reader/useReaderSessionCommands";
import type { EpisodeIndex, TocEpisode } from "../../features/reader/types";
import { detectWebKitEngine } from "../../features/reader/verticalPagination";
import { useAutoClearedNotice } from "../../hooks/useAutoClearedNotice";
import { useExtraction } from "../../hooks/useExtraction";
import { useTouchDevice } from "../../hooks/useMediaQuery";
import { useReaderBookmarks } from "../../hooks/useReaderBookmarks";
import { useReaderControlsLayout } from "../../hooks/useReaderControlsLayout";
import { useReaderFullscreen } from "../../hooks/useReaderFullscreen";
import { useReaderImageViewer } from "../../hooks/useReaderImageViewer";
import { useReaderAIProofread } from "../../hooks/useReaderAIProofread";
import { useReaderPagingState } from "../../hooks/useReaderPagingState";
import { useReaderPanels } from "../../hooks/useReaderPanels";
import { useReaderPreferences } from "../../hooks/useReaderPreferences";
import { useReaderSpeech } from "../../hooks/useReaderSpeech";
import { useReaderSyncConflictResolution } from "../../hooks/useReaderSyncConflictResolution";
import {
  createEmptyReaderAiAssistantState,
  type ReaderAiAssistantState
} from "../../ReaderAiAssistantPanel";
import { loadReaderLocalPreferences } from "../../readerPreferences";
import type { AppliedReaderStateAutoSaveGuard } from "../../readerStateAutoSaveGuard";
import { formatDate } from "../../shared/date";
import type { ReaderScreenModel } from "../ReaderShell";
import { useReaderCommands } from "./useReaderCommands";
import { useReaderDerivedState } from "./useReaderDerivedState";
import { useReaderEffects } from "./useReaderEffects";
import { useReaderJumpHistory } from "./useReaderJumpHistory";
import { useReaderPagingHelpers } from "./useReaderPagingHelpers";
import { useReaderRefs } from "./useReaderRefs";

type ScreenMode = "library" | "reader";

type InitialReaderSelection = {
  illustrationMemoId?: string;
  episodeIndex: EpisodeIndex | null;
  position: number | null;
  screenMode: ScreenMode;
};

type UseReaderWorkspaceModelOptions = {
  clientUpdateRequired: ApiClientUpdateRequiredEventDetail | null;
  currentNovel: NovelSummary | null;
  error: string | null;
  initialSelection: InitialReaderSelection;
  libraryReloadKey: number;
  selectedNovelId: string | null;
  setError: Dispatch<SetStateAction<string | null>>;
  setNovels: Dispatch<SetStateAction<NovelSummary[]>>;
  setSelectedNovelId: Dispatch<SetStateAction<string | null>>;
};

function createReaderClientId(currentCrypto: Crypto | undefined = typeof crypto === "undefined" ? undefined : crypto): string {
  if (currentCrypto && typeof currentCrypto.randomUUID === "function") {
    return currentCrypto.randomUUID();
  }

  return `reader-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`;
}

export function useReaderWorkspaceModel({
  clientUpdateRequired,
  currentNovel,
  error,
  initialSelection,
  libraryReloadKey,
  selectedNovelId,
  setError,
  setNovels,
  setSelectedNovelId
}: UseReaderWorkspaceModelOptions) {
  const initialReaderLocalPreferences = useMemo(() => loadReaderLocalPreferences(), []);
  const readerClientId = useMemo(() => createReaderClientId(), []);
  const [tocPage, setTocPage] = useState(1);
  const {
    bookmarks,
    episode,
    isEpisodeLoading,
    isNovelLoading,
    isReaderLoadingOverlayVisible,
    openSelectedNovelInReaderRef,
    pendingReadingStateKeyRef,
    readerSyncConflictResolutionState,
    readerState,
    readerSyncConflict,
    screenMode,
    selectedEpisodeIndex,
    selectedEpisodeIndexRef,
    selectedPosition,
    selectedPositionRef,
    toc,
    activeReaderSettings,
    commands: readerSessionCommands,
    isReaderCorrectionUnavailable
  } = useReaderSession({
    initialEpisodeIndex: initialSelection.episodeIndex,
    initialPosition: initialSelection.position,
    initialScreenMode: initialSelection.screenMode,
    libraryReloadKey,
    onError: setError,
    readerClientId,
    selectedNovelId,
    setSelectedNovelId,
    setNovels
  });
  const [readerAiAssistantState, setReaderAiAssistantState] = useState<ReaderAiAssistantState>(() =>
    createEmptyReaderAiAssistantState()
  );
  const [previousVolume, setPreviousVolume] = useState(false);
  const [spoilerIncludeCurrentEpisode, setSharedIncludeCurrentEpisode] = useState(false);

  useEffect(() => {
    if (screenMode !== "reader") { setSharedIncludeCurrentEpisode(false); setPreviousVolume(false); }
  }, [screenMode]);

  const [readerNotice, setReaderNotice] = useAutoClearedNotice(2400);
  const {
    displayedEpisode,
    generate: handleGenerateReaderAIProofread,
    isShowingProofread: isShowingReaderAIProofread,
    remove: handleDeleteReaderAIProofread,
    result: readerAIProofreadResult,
    setIsShowingProofread: setIsShowingReaderAIProofread,
    state: readerAIProofreadState
  } = useReaderAIProofread(episode, setError);
  const [pendingNextEpisodeConfirmation, setPendingNextEpisodeConfirmation] = useState<TocEpisode | null>(null);
  const appliedReaderStateAutoSaveGuardRef = useRef<AppliedReaderStateAutoSaveGuard | null>(null);
  const isNextEpisodeConfirmationOpen = pendingNextEpisodeConfirmation !== null;
  const {
    bottomButtons,
    setBottomButtons,
    debugPageOverflow,
    handleResetReaderPreferences,
    handleRetryReaderExperimentalFontLoad,
    readerArticleFontFamilyCss,
    readerArticleFontWeight,
    readerExperimentalFontId,
    readerExperimentalFontLayoutVersion,
    readerExperimentalFontLoadStatus,
    readerExperimentalFontWeight,
    readerFontFamily,
    readerFontSizePx,
    readerLetterSpacingEm,
    readerTheme,
    readingMode,
    reverseTapPageNavigation,
    setDebugPageOverflow,
    setReaderExperimentalFontId,
    setReaderExperimentalFontWeight,
    setReaderFontFamily,
    setReaderFontSizePx,
    setReaderLetterSpacingEm,
    setReaderTheme,
    setReadingMode,
    setReverseTapPageNavigation
  } = useReaderPreferences({
    initialLocalPreferences: initialReaderLocalPreferences,
    setError,
    setReaderNotice
  });
  const {
    imageViewerStageRef,
    nextEpisodeConfirmPrimaryButtonRef,
    nextEpisodeConfirmReturnFocusRef,
    readerControlsRef,
    readerOverflowRef,
    readerPageIndicatorRef,
    readerPanelRef,
    readerShellRef,
    readerViewportRef
  } = useReaderRefs();
  const {
    imageViewer,
    imageViewerZoomPercent,
    isImageViewerDragging,
    isImageViewerInfoOpen,
    closeImageViewer,
    openImageViewer,
    setImageViewerZoomPercent,
    setIsImageViewerInfoOpen,
    handleImageViewerPointerDown,
    handleImageViewerPointerMove,
    handleImageViewerPointerUp
  } = useReaderImageViewer();
  const {
    currentPageIndex,
    isEpisodeLayoutReady,
    layoutAnchorPositionRef,
    movePage,
    resetPageIndex,
    setCurrentPageIndex,
    setIsEpisodeLayoutReady,
    setTotalPages,
    setVerticalLastPageReservePx,
    shouldCapturePageAnchorRef,
    totalPages,
    verticalLastPageReservePx
  } = useReaderPagingState({
    initialPosition: initialSelection.position,
    onSelectedPositionChange: readerSessionCommands.updateSelectedPosition
  });
  const readerCommands = useReaderSessionCommands({
    currentEpisodeIndex: episode?.episodeIndex ?? null,
    layoutAnchorPositionRef,
    onError: setError,
    openSelectedNovelInReaderRef,
    sessionCommands: readerSessionCommands,
    setIsEpisodeLayoutReady,
    shouldCapturePageAnchorRef,
    toc
  });
  const {
    handleReturnToLibrary,
    handleToggleReaderFullscreen,
    isReaderFullscreen,
    isReaderPseudoFullscreen
  } = useReaderFullscreen({
    onReturnToLibrary: readerCommands.returnToLibrary,
    readerShellRef,
    screenMode,
    setReaderNotice
  });

  // biome-ignore lint/correctness/useExhaustiveDependencies: reader context changes should dismiss the pending episode confirmation.
  useEffect(() => {
    setPendingNextEpisodeConfirmation(null);
  }, [currentPageIndex, screenMode, selectedEpisodeIndex, selectedNovelId, toc]);

  const {
    activeReaderPanel,
    animateReaderMenuEntrance,
    closeActiveReaderPanel,
    closeExtractionPanel,
    closeReaderPanel,
    storyGuideTab,
    lastStoryGuideTab,
    openWorldMap,
    setWorldMapDirty,
    isReaderAiAssistantOpen,
    isReaderSelectionOpen,
    isReaderIllustrationOpen,
    isReaderMemoOpen,
    isReaderBookmarksOpen,
    isReaderExperimentalFontOpen,
    isReaderSettingsOpen,
    isReaderSpeechOpen,
    isReaderJumpHistoryOpen,
    isReaderTocOpen,
    isReaderOverflowOpen,
    openCharacterSummaryPanel,
    openReaderAiAssistantPanel,
    openReaderSelectionPanel,
    openTermsPanel,
    setIsReaderOverflowOpen,
    showReaderMenu,
    toggleReaderPanel
  } = useReaderPanels({
    closeImageViewer,
    isImageViewerOpen: imageViewer !== null,
    readerControlsRef,
    readerOverflowRef,
    readerPanelRef,
    screenMode,
    selectedNovelId
  });
  const isReaderModalOpen = isNextEpisodeConfirmationOpen || readerSyncConflict !== null || isReaderIllustrationOpen;
  const { readerControlViewportWidth, readerPageIndicatorWidth } = useReaderControlsLayout({
    currentPageIndex,
    episode: displayedEpisode,
    readerPageIndicatorRef,
    readerShellRef,
    readerViewportRef,
    screenMode,
    totalPages
  });
  const isWebKitEngine = useMemo(() => detectWebKitEngine(), []);
  const isTouchDevice = useTouchDevice();
  const selectedBottomButtons = resolveReaderBottomButtons(bottomButtons, isTouchDevice);
  const isReaderCenterMenuOpen = activeReaderPanel === "center-menu";
  function handleBottomButtonChange(id: ReaderBottomButton, enabled: boolean) {
    setBottomButtons((current) => {
      const buttons = resolveReaderBottomButtons(current, isTouchDevice);
      return enabled ? [...buttons, id] : buttons.filter((button) => button !== id);
    });
  }
  const {
    clearVerticalPageVisibility,
    getCurrentPageIndexFromViewport,
    getCurrentReaderViewportPosition,
    getPagingMetrics,
    invalidateVerticalPageSnapshot,
    measureVerticalPages,
    prepareVerticalPageSnapshot,
    scrollToPage,
    syncVerticalPageVisibility,
    verticalPagingCacheRef
  } = useReaderPagingHelpers({
    currentPageIndex,
    episode: displayedEpisode,
    readerArticleFontFamilyCss,
    readerArticleFontWeight,
    readerExperimentalFontLayoutVersion,
    readerFontSizePx,
    readerLetterSpacingEm,
    readerViewportRef,
    readingMode,
    verticalLastPageReservePx
  });
  const currentPageIndexRef = useRef(currentPageIndex);
  currentPageIndexRef.current = currentPageIndex;
  const movePageWithCachedScroll = useCallback(
    (direction: -1 | 1) => {
      const nextPageIndex = Math.min(Math.max(currentPageIndexRef.current + direction, 0), totalPages - 1);
      currentPageIndexRef.current = nextPageIndex;
      const viewport = readerViewportRef.current;
      if (viewport) {
        scrollToPage(viewport, nextPageIndex, readingMode);
      }
      movePage(direction);
    },
    [movePage, readerViewportRef, readingMode, scrollToPage, totalPages]
  );
  const isReaderKeyboardPagingBlocked =
    imageViewer !== null || activeReaderPanel !== null || isReaderOverflowOpen || readerSyncConflict !== null;
  const [isShowingAllBookmarks, setIsShowingAllBookmarks] = useState(false);
  const [isTocStoryExpanded, setIsTocStoryExpanded] = useState(false);
  const {
    canMoveForwardReaderPage,
    canOpenNextEpisode,
    canOpenPreviousEpisode,
    canUseNextPageButton,
    canUsePreviousPageButton,
    canUseReaderPageActions,
    currentTocEpisodeIndex,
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
    tocStoryPreview,
    tocStoryText,
    visibleTocEpisodes
  } = useReaderDerivedState({
    currentNovel,
    currentPageIndex,
    episode: displayedEpisode,
    imageViewer,
    imageViewerZoomPercent,
    isEpisodeLayoutReady,
    isEpisodeLoading,
    isReaderModalOpen,
    isTocStoryExpanded,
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
  });
  const {
    handleReaderSpeechPause,
    handleReaderSpeechPlay,
    handleReaderSpeechResume,
    isReaderSpeechPaused,
    isReaderSpeechPlaying,
    isReaderSpeechProgressAutoScrollSuppressed,
    isReaderSpeechSupported,
    logReaderSpeechDebugEvent,
    readerSpeechActiveChunkIndex,
    readerSpeechChunks,
    readerSpeechDebugHighlight,
    readerSpeechEnabled,
    readerSpeechPreferRubyText,
    readerSpeechRate,
    readerSpeechState,
    readerSpeechVoiceUri,
    readerSpeechVoices,
    setReaderSpeechDebugHighlight,
    setReaderSpeechEnabled,
    setReaderSpeechPreferRubyText,
    setReaderSpeechRate,
    setReaderSpeechVoiceUri,
    stopReaderSpeech
  } = useReaderSpeech({
    currentPageIndex,
    episode: displayedEpisode,
    getCurrentPageIndexFromViewport,
    getCurrentReaderViewportPosition,
    getPagingMetrics,
    initialDebugHighlight: initialReaderLocalPreferences.speechDebugHighlight,
    initialEnabled: initialReaderLocalPreferences.speechEnabled,
    initialPreferRubyText: initialReaderLocalPreferences.speechPreferRubyText,
    initialRate: initialReaderLocalPreferences.speechRate,
    initialVoiceUri: initialReaderLocalPreferences.speechVoiceUri,
    readerViewportRef,
    readingMode,
    renderedEpisodeHtml,
    screenMode,
    scrollToPage,
    selectedEpisodeIndex,
    selectedEpisodeIndexRef,
    selectedPositionRef,
    setCurrentPageIndex,
    setError,
    setIsReaderOverflowOpen,
    setReaderNotice,
    setSelectedPosition: readerSessionCommands.updateSelectedPosition
  });
  // biome-ignore lint/correctness/useExhaustiveDependencies: bookmark expansion resets when the selected novel changes.
  useEffect(() => {
    setIsShowingAllBookmarks(false);
  }, [selectedNovelId]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: TOC story expansion resets when the selected novel changes.
  useEffect(() => {
    setIsTocStoryExpanded(false);
  }, [selectedNovelId]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: reader AI state and shared boundary reset when the selected novel changes.
  useEffect(() => {
    setReaderAiAssistantState(createEmptyReaderAiAssistantState());
    setSharedIncludeCurrentEpisode(false);
    setPreviousVolume(false);
  }, [selectedNovelId]);

  useEffect(() => {
    if (tocPage !== tocPagination.currentPage) {
      setTocPage(tocPagination.currentPage);
    }
  }, [tocPage, tocPagination.currentPage]);

  useEffect(() => {
    setTocPage((currentPage) => (currentPage === selectedTocPage ? currentPage : selectedTocPage));
  }, [selectedTocPage]);

  useEffect(() => {
    if (!isReaderTocOpen) {
      return;
    }

    setTocPage((currentPage) => (currentPage === selectedTocPage ? currentPage : selectedTocPage));
  }, [isReaderTocOpen, selectedTocPage]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: visible entries changing should re-run the selected TOC scroll.
  useEffect(() => {
    if (!isReaderTocOpen || selectedEpisodeIndex === null) {
      return;
    }

    const selectedTocEntry = Array.from(
      readerPanelRef.current?.querySelectorAll<HTMLElement>('[data-reader-panel-item="toc-episode"]') ?? []
    ).find((entry) => entry.dataset.episodeIndex === selectedEpisodeIndex);

    selectedTocEntry?.scrollIntoView({ block: "center", inline: "nearest" });
  }, [isReaderTocOpen, selectedEpisodeIndex, visibleTocEpisodes]);

  const {
    createCurrentBookmark: handleCreateBookmark,
    deleteBookmarkById: handleDeleteBookmark,
    isBookmarkSaving,
    latestBookmark,
    pendingBookmarkId,
    visibleBookmarks
  } = useReaderBookmarks({
    bookmarks,
    episodeDisplayLookup,
    isShowingAllBookmarks,
    preferFriendlyEpisodeLabels,
    readerViewportRef,
    readingMode,
    selectedEpisodeIndex,
    selectedNovelId,
    setBookmarks: readerSessionCommands.updateBookmarks,
    setError,
    setNovels,
    setReaderNotice,
    setSelectedPosition: readerSessionCommands.updateSelectedPosition
  });
  const volumeBoundary = resolveVolumeBoundary(
    toc?.novelId === selectedNovelId ? toc.episodes : [], currentTocEpisodeIndex,
    spoilerIncludeCurrentEpisode, previousVolume, setPreviousVolume, (index) => {
      const episode = episodeDisplayLookup.get(index);
      return formatBoundaryLabel(episode, String(episode?.order ?? index));
    }
  );
  const {
    activeJobs: characterSummaryActiveJobs,
    canClear: characterSummaryCanClear,
    canGenerate: characterSummaryCanGenerate,
    completedJobs: characterSummaryCompletedJobs,
    controllingJobId: characterSummaryControllingJobId,
    data: characterSummaryData,
    termsData,
    extractionListControls,
    defaultUpToEpisodeOrder: characterSummaryDefaultUpToEpisodeOrder,
    error: characterSummaryError,
    handleClear: handleClearCharacterSummary,
    handleControlJob: handleControlCharacterSummaryJob,
    handleGenerate: handleGenerateCharacterSummary,
    handleOpen: handleOpenCharacterSummary,
    handleOpenTerms,
    isClearing: isCharacterSummaryClearing,
    isLoading: isCharacterSummaryLoading,
    isSubmitting: isCharacterSummarySubmitting,
    notice: characterSummaryNotice,
    requestedGenerationStrategy: characterSummaryGenerationStrategy,
    requestedUpToEpisodeIndex: characterSummaryUpToEpisodeIndex,
    setRequestedGenerationStrategy: setCharacterSummaryGenerationStrategy,
    setIncludeCurrentEpisode: setSpoilerIncludeCurrentEpisode,
    setRequestedUpToEpisodeIndex: setCharacterSummaryUpToEpisodeIndex
  } = useExtraction({
    volumeBoundaryOrder: volumeBoundary?.order,
    currentTocEpisodeIndex,
    formatEpisodeOrderLabel: formatCharacterSummaryEpisodeOrder,
    includeCurrentEpisode: spoilerIncludeCurrentEpisode,
    onIncludeCurrentEpisodeChange: setSharedIncludeCurrentEpisode,
    activeTab: storyGuideTab === "characters" || storyGuideTab === "terms" ? storyGuideTab : null,
    onClosePanel: closeExtractionPanel,
    onOpenPanel: openCharacterSummaryPanel,
    onOpenTermsPanel: openTermsPanel,
    screenMode,
    selectedNovelId,
    setReaderNotice,
    toc
  });

  function handleOpenStoryGuide() {
    if (lastStoryGuideTab === "world-map") openWorldMap();
    else if (lastStoryGuideTab === "terms") void handleOpenTerms();
    else void handleOpenCharacterSummary();
  }

  const { jumpToEpisode, jumpRevision, loadJumpHistory, illustrationMemoId, finishIllustrationJump } = useReaderJumpHistory({
    initialIllustrationMemoId: initialSelection.illustrationMemoId,
    novelId: selectedNovelId,
    episodeIndex: selectedEpisodeIndex,
    hasStableEpisode: hasStableReaderEpisode,
    error,
    getViewportPosition: getCurrentReaderViewportPosition,
    openEpisode: readerCommands.openEpisode,
    selectedPosition,
    setNotice: setReaderNotice
  });

  const {
    handleApplyReaderSyncConflict,
    handleOverwriteReaderSyncConflict,
    readerSyncConflictResolutionError
  } = useReaderSyncConflictResolution({
    appliedReaderStateAutoSaveGuardRef,
    closeActiveReaderPanel,
    closeImageViewer,
    episode,
    getCurrentReaderViewportPosition,
    handleOpenEpisode: jumpToEpisode,
    toc,
    hasStableReaderEpisode,
    isEpisodeLoading,
    isReaderLoadingOverlayVisible,
    pendingReadingStateKeyRef,
    savePosition: readerSessionCommands.savePosition,
    readerSyncConflict,
    readerSyncConflictResolutionState,
    selectedEpisodeIndex,
    selectedNovelId,
    selectedPosition,
    setError,
    setIsReaderOverflowOpen,
    setPendingNextEpisodeConfirmation,
    setReaderNotice,
    applyServerState: readerSessionCommands.applyServerState,
    clearReaderSyncConflict: readerSessionCommands.clearReaderSyncConflict,
    markReaderSyncConflictResolution: readerSessionCommands.markReaderSyncConflictResolution,
    stopReaderSpeech
  });

  useReaderEffects({
    illustrationMemoId,
    finishIllustrationJump,
    illustrationsLoaded,
    jumpRevision,
    appliedReaderStateAutoSaveGuardRef,
    clearVerticalPageVisibility,
    currentPageIndex,
    debugPageOverflow,
    episode: displayedEpisode,
    getCurrentPageIndexFromViewport,
    getCurrentReaderViewportPosition,
    getPagingMetrics,
    hasStableReaderEpisode,
    illustrationUrls,
    isEpisodeLayoutReady,
    isEpisodeLoading,
    isReaderFullscreen,
    isReaderSpeechProgressAutoScrollSuppressed,
    invalidateVerticalPageSnapshot,
    layoutAnchorPositionRef,
    logReaderSpeechDebugEvent,
    measureVerticalPages,
    openImageViewer,
    pendingReadingStateKeyRef,
    prepareVerticalPageSnapshot,
    readerArticleFontFamilyCss,
    readerArticleFontWeight,
    readerExperimentalFontLayoutVersion,
    readerFontSizePx,
    readerLetterSpacingEm,
    readerSessionCommands,
    readerSpeechState,
    readerStateStateVersion: readerState?.stateVersion,
    readerSyncConflict,
    readerSyncConflictResolutionState,
    readerViewportRef,
    readingMode,
    resetPageIndex,
    savedReadingStateKey,
    screenMode,
    scrollToPage,
    selectedEpisodeIndex,
    selectedEpisodeIndexRef,
    selectedNovelId,
    selectedPosition,
    selectedPositionRef,
    setCurrentPageIndex,
    setError,
    setIsEpisodeLayoutReady,
    setTotalPages,
    setVerticalLastPageReservePx,
    shouldCapturePageAnchorRef,
    syncVerticalPageVisibility,
    totalPages,
    verticalLastPageReservePx,
    verticalPagingCacheRef
  });

  const {
    handleConfirmNextEpisode,
    handleNextEpisodeConfirmationBackdropClick,
    handleNextEpisodeConfirmationCloseClick,
    handleNextEpisodeConfirmationKeyDown,
    handleOpenBookmark,
    handleResetReaderSpeechPreferences,
    handleViewportClick,
    handleViewportTouchCancel,
    handleViewportTouchEnd,
    handleViewportTouchStart,
    readerCenterMenuActions,
    readerOverflowActions,
    readerVisibleActions
  } = useReaderCommands({
    jumpToEpisode,
    bottomButtons: selectedBottomButtons,
    isReaderCenterMenuOpen,
    canMoveForwardReaderPage,
    canOpenNextEpisode,
    canOpenPreviousEpisode,
    canUseNextPageButton,
    canUsePreviousPageButton,
    canUseReaderPageActions,
    closeReaderPanel,
    edgeTapPageMoveDirections,
    episode: displayedEpisode,
    episodeContentEtag: episode?.contentEtag ?? null,
    handleCreateBookmark,
    handleOpenStoryGuide,
    handleReturnToLibrary,
    handleToggleReaderFullscreen,
    hasUnlistedEpisodes,
    isBookmarkSaving,
    isStoryGuideOpen: storyGuideTab !== null,
    isEpisodeLoading,
    isReaderAiAssistantAvailable: false,
    isReaderAiAssistantOpen,
    isReaderIllustrationOpen,
    isReaderMemoOpen,
    isReaderAiAssistantUnavailableMessage: null,
    isReaderBookmarksOpen,
    isReaderExperimentalFontOpen,
    isReaderFullscreen,
    isReaderKeyboardPagingBlocked,
    isReaderModalOpen,
    isReaderSettingsOpen,
    isReaderSpeechOpen,
    isReaderSpeechPaused,
    isReaderSpeechPlaying,
    isReaderJumpHistoryOpen,
    isReaderTocOpen,
    isTouchDevice,
    movePage: movePageWithCachedScroll,
    nextEpisode,
    nextEpisodeConfirmPrimaryButtonRef,
    nextEpisodeConfirmReturnFocusRef,
    pageMoveDirections,
    pendingNextEpisodeConfirmation,
    previousEpisode,
    readerCommands,
    readerControlViewportWidth,
    readerForwardPageDirection,
    readingMode,
    readerPageIndicatorWidth,
    readerViewportRef,
    screenMode,
    setIsReaderOverflowOpen,
    setPendingNextEpisodeConfirmation,
    setReaderNotice,
    setReaderSpeechDebugHighlight,
    setReaderSpeechEnabled,
    setReaderSpeechPreferRubyText,
    setReaderSpeechRate,
    setReaderSpeechVoiceUri,
    stopReaderSpeech,
    toggleReaderPanel
  });

  const displayedPageNumber = currentPageIndex + 1;
  const model: ReaderScreenModel = {
    speech: {
      isReaderSpeechOpen,
      isReaderSpeechPaused,
      isReaderSpeechPlaying,
      isReaderSpeechSupported,
      readerSpeechActiveChunkIndex,
      readerSpeechChunks,
      readerSpeechDebugHighlight,
      readerSpeechEnabled,
      readerSpeechPreferRubyText,
      readerSpeechRate,
      readerSpeechVoiceUri,
      readerSpeechVoices,
      handleReaderSpeechPause,
      handleReaderSpeechPlay,
      handleReaderSpeechResume,
      handleResetReaderSpeechPreferences,
      setReaderSpeechDebugHighlight,
      setReaderSpeechEnabled,
      setReaderSpeechPreferRubyText,
      setReaderSpeechRate,
      setReaderSpeechVoiceUri,
      stopReaderSpeech
    },
    imageViewer: {
      imageViewer,
      imageViewerWidth,
      imageViewerZoomPercent,
      openImageViewer,
      isImageViewerDragging,
      isImageViewerInfoOpen,
      closeImageViewer,
      handleImageViewerPointerDown,
      handleImageViewerPointerMove,
      handleImageViewerPointerUp,
      setImageViewerZoomPercent,
      setIsImageViewerInfoOpen,
      imageViewerStageRef
    },
    extraction: {
      characterSummaryActiveJobs,
      characterSummaryCanClear,
      characterSummaryCanGenerate,
      characterSummaryCompletedJobs,
      characterSummaryControllingJobId,
      characterSummaryData,
      characterSummaryDefaultUpToEpisodeOrder,
      characterSummaryError,
      characterSummaryGenerationStrategy,
      volumeBoundary,
      spoilerIncludeCurrentEpisode,
      characterSummaryNotice,
      characterSummaryUpToEpisodeIndex,
      isCharacterSummaryClearing,
      isCharacterSummaryLoading,
      storyGuideTab,
      openWorldMap,
      setWorldMapDirty,
      isCharacterSummarySubmitting,
      termsData,
      extractionListControls,
      formatCharacterSummaryEpisodeOrder,
      handleClearCharacterSummary,
      handleControlCharacterSummaryJob,
      handleGenerateCharacterSummary,
      handleOpenCharacterSummary,
      handleOpenTerms,
      setCharacterSummaryGenerationStrategy,
      setSpoilerIncludeCurrentEpisode,
      setCharacterSummaryUpToEpisodeIndex
    },
    bookmarks: {
      bookmarks,
      isBookmarkSaving,
      isReaderBookmarksOpen,
      isShowingAllBookmarks,
      pendingBookmarkId,
      visibleBookmarks,
      handleCreateBookmark,
      handleDeleteBookmark,
      handleOpenBookmark,
      setIsShowingAllBookmarks
    },
    preferences: {
      bottomButtons: selectedBottomButtons,
      handleBottomButtonChange,
      activeReaderSettings,
      debugPageOverflow,
      isReaderExperimentalFontOpen,
      isReaderSettingsOpen,
      preferFriendlyEpisodeLabels,
      readerArticleFontFamilyCss,
      readerArticleFontWeight,
      readerExperimentalFontId,
      readerExperimentalFontLoadStatus,
      readerExperimentalFontWeight,
      readerFontFamily,
      readerFontSizePx,
      readerLetterSpacingEm,
      readerTheme,
      readingMode,
      reverseTapPageNavigation,
      handleResetReaderPreferences,
      handleRetryReaderExperimentalFontLoad,
      setDebugPageOverflow,
      setReaderExperimentalFontId,
      setReaderExperimentalFontWeight,
      setReaderFontFamily,
      setReaderFontSizePx,
      setReaderLetterSpacingEm,
      setReaderTheme,
      setReadingMode,
      setReverseTapPageNavigation
    },
    sync: {
      readerSyncConflict,
      readerSyncConflictEpisodeLabel,
      readerSyncConflictResolutionError,
      readerSyncConflictResolutionState,
      handleApplyReaderSyncConflict,
      handleOverwriteReaderSyncConflict
    },
    proofread: {
      isReaderCorrectionUnavailable,
      readerAIProofreadState,
      hasReaderAIProofread: readerAIProofreadResult?.status === "ready",
      isShowingReaderAIProofread,
      handleGenerateReaderAIProofread,
      handleDeleteReaderAIProofread,
      setIsShowingReaderAIProofread
    },
    navigation: {
      jumpToEpisode,
      loadJumpHistory,
      isReaderJumpHistoryOpen,
      isReaderTocOpen,
      pendingNextEpisodeConfirmation,
      toc,
      tocPagination,
      visibleTocEpisodes,
      handleConfirmNextEpisode,
      handleNextEpisodeConfirmationBackdropClick,
      handleNextEpisodeConfirmationCloseClick,
      handleNextEpisodeConfirmationKeyDown,
      readerSessionCommands,
      setTocPage,
      nextEpisodeConfirmPrimaryButtonRef
    },
    controls: {
      animateReaderMenuEntrance,
      isReaderCenterMenuOpen,
      isReaderPanelOpen: activeReaderPanel !== null,
      showReaderMenu,
      isReaderFullscreen,
      isReaderOverflowOpen,
      isReaderPseudoFullscreen,
      readerAiAssistantUnavailableMessage: null,
      readerCenterMenuActions,
      readerOverflowActions,
      readerVisibleActions,
      closeActiveReaderPanel,
      closeReaderPanel,
      setIsReaderOverflowOpen,
      readerControlsRef,
      readerOverflowRef,
      readerPageIndicatorRef,
      readerPanelRef
    },
    panels: {
      isReaderAiAssistantOpen,
      isReaderSelectionOpen,
      isReaderIllustrationOpen,
      isReaderMemoOpen,
      readerAiAssistantState,
      illustrations,
      openReaderAiAssistantPanel,
      openReaderSelectionPanel,
      setReaderAiAssistantState
    },
    viewport: {
      displayedPageNumber,
      isTouchDevice,
      isWebKitEngine,
      readerInfoPageLabel,
      totalPages,
      verticalLastPageReservePx,
      getCurrentReaderViewportPosition,
      handleViewportClick,
      handleViewportTouchCancel,
      handleViewportTouchEnd,
      handleViewportTouchStart,
      readerShellRef,
      readerViewportRef,
      selectedPositionRef
    },
    episode: {
      clientUpdateRequired,
      currentNovel,
      episode: displayedEpisode,
      episodeDisplayLookup,
      error,
      hasStableReaderEpisode,
      isEpisodeLoading,
      isReaderLoadingOverlayVisible,
      readerInfoEpisodeReferenceLabel,
      readerInfoEpisodeTitle,
      readerInfoSourceUrl,
      readerLoadingEpisodeTitle,
      readerNotice,
      renderedEpisodeHtml,
      selectedEpisodeIndex,
      selectedNovelId,
      sourceNovelTitle: currentNovel?.title ?? toc?.title ?? "小説",
      formatDate,
      setError
    }
  };

  return {
    model,
    screenMode,
    commands: {
      handleDeleteBookmark,
      handleOpenBookmark,
      readerCommands,
      readerSessionCommands
    },
    metadata: {
      episodeDisplayLookup,
      isNovelLoading,
      isShowingAllBookmarks,
      isTocStoryExpanded,
      latestBookmark,
      pendingBookmarkId,
      preferFriendlyEpisodeLabels,
      setIsShowingAllBookmarks,
      setIsTocStoryExpanded,
      setTocPage,
      tocPagination,
      tocStoryPreview,
      tocStoryText,
      visibleBookmarks,
      visibleTocEpisodes
    },
    selection: {
      bookmarks,
      selectedEpisodeIndex,
      selectedPosition,
      toc
    }
  };
}

export type ReaderWorkspaceModel = ReturnType<typeof useReaderWorkspaceModel>;
