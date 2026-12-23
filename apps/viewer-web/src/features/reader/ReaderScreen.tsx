import type { VolumeBoundary } from "./SpoilerBoundaryControl";
import { VolumeEpisodes } from "./VolumeEpisodes";
import { isTocEpisodeFetched } from "./tocEpisodeAvailability";
import { useEffect, useRef, useState } from "react";
import type { EpisodeMemoImage } from "../memos/api";
import { getIllustrationTarget } from "../illustration/paragraph";
import type { Illustration } from "../illustration/api";
import { IllustrationDialog } from "../illustration/IllustrationDialog";
import { WorldMapPanel } from "../world-map/WorldMapPanel";
import { ReaderExtractionTabs, type StoryGuideTab } from "../../ReaderExtractionTabs";
import { ReaderJumpHistory } from "./ReaderJumpHistory";
import type { ReaderJumpEntry } from "./jumpHistory";
import { MemoDialog } from "../memos/MemoDialog";
import type {
  Dispatch,
  KeyboardEvent as ReactKeyboardEvent,
  MouseEvent as ReactMouseEvent,
  MutableRefObject,
  PointerEvent as ReactPointerEvent,
  RefObject,
  SetStateAction,
  TouchEvent as ReactTouchEvent
} from "react";
import { ListPaginationControls } from "../../ListPaginationControls";
import { ReaderAiAssistantPanel, type ReaderAiAssistantState } from "../../ReaderAiAssistantPanel";
import { ReaderBookmarkPanel } from "../../ReaderBookmarkPanel";
import { ReaderBottomControls, type ReaderControlAction } from "../../ReaderBottomControls";
import { ReaderCenterMenu } from "../../ReaderCenterMenu";
import { ReaderCharacterSummaryPanel } from "../../ReaderCharacterSummaryPanel";
import { ReaderTermListPanel } from "../../ReaderTermListPanel";
import { ReaderExperimentalFontPanel } from "../../ReaderExperimentalFontPanel";
import { ReaderFloatingPanel } from "../../ReaderFloatingPanel";
import { ReaderImageViewer, type ImageViewerState } from "../../ReaderImageViewer";
import { ReaderPager } from "../../ReaderPager";
import { ReaderSelectionPanel } from "../../ReaderSelectionPanel";
import { ReaderSettingsPanel } from "../../ReaderSettingsPanel";
import { ReaderSpeechPanel } from "../../ReaderSpeechPanel";
import { ReaderSyncConflictPanel } from "../../ReaderSyncConflictPanel";
import type { ApiClientUpdateRequiredEventDetail } from "../../api/contract";
import type { CharacterSummaryResponsePage } from "../characters/types";
import type { ExtractionGenerationStrategy, ExtractionJobSummary } from "../extraction/types";
import type { TermsResponsePage } from "../terms/types";
import type { ExtractionListControls } from "../extraction/listPage";
import type { NovelSummary } from "../library/types";
import type { ReaderSpeechChunk, ReaderSpeechVoiceOption } from "../../readerSpeech";
import type { ReaderExperimentalFontId, ReaderExperimentalFontWeight, ReadingMode } from "../../readerPreferences";
import type { ReaderSyncConflict, ReaderSyncConflictResolutionState } from "../../hooks/useReaderState";
import type { ReaderAIProofreadState } from "../../hooks/useReaderAIProofread";
import {
  buildEpisodeLabel,
  formatBoundaryLabel,
  formatEpisodeIndexLabel,
  type EpisodeDisplayReference
} from "./episodeLabels";
import type { PaginationResult } from "../library/pagination";
import { ReaderShell } from "./ReaderShell";
import type {
  Bookmark,
  EpisodeIndex,
  EpisodeResponse,
  NovelReaderSettingsResponse,
  ReaderFontFamily,
  ReaderTheme,
  TocEpisode,
  TocResponse
} from "./types";
import type { ReaderBottomButton } from "./bottomButtons";
import { ReaderPanelWorkspaceContext } from "./readerPanelWorkspace";
import { ReaderNovelSearch } from "./ReaderNovelSearch";
import type { ReaderSessionCommands as ReaderStateCommands } from "./useReaderSession";

type ReaderExperimentalFontLoadStatus = "idle" | "loading" | "ready" | "error";

export type ReaderScreenModel = {
  speech: {
    isReaderSpeechOpen: boolean;
    isReaderSpeechPaused: boolean;
    isReaderSpeechPlaying: boolean;
    isReaderSpeechSupported: boolean;
    readerSpeechActiveChunkIndex: number | null;
    readerSpeechChunks: ReaderSpeechChunk[];
    readerSpeechDebugHighlight: boolean;
    readerSpeechEnabled: boolean;
    readerSpeechPreferRubyText: boolean;
    readerSpeechRate: number;
    readerSpeechVoiceUri: string | null;
    readerSpeechVoices: ReaderSpeechVoiceOption[];
    handleReaderSpeechPause: () => Promise<void>;
    handleReaderSpeechPlay: () => Promise<void>;
    handleReaderSpeechResume: () => Promise<void>;
    handleResetReaderSpeechPreferences: () => void;
    setReaderSpeechDebugHighlight: Dispatch<SetStateAction<boolean>>;
    setReaderSpeechEnabled: Dispatch<SetStateAction<boolean>>;
    setReaderSpeechPreferRubyText: Dispatch<SetStateAction<boolean>>;
    setReaderSpeechRate: Dispatch<SetStateAction<number>>;
    setReaderSpeechVoiceUri: Dispatch<SetStateAction<string | null>>;
    stopReaderSpeech: (options?: { notice?: string | null }) => Promise<void>;
  };
  imageViewer: {
    imageViewer: ImageViewerState | null;
    imageViewerWidth: number | null;
    imageViewerZoomPercent: number;
    openImageViewer: (image: ImageViewerState) => void;
    isImageViewerDragging: boolean;
    isImageViewerInfoOpen: boolean;
    closeImageViewer: () => void;
    handleImageViewerPointerDown: (event: ReactPointerEvent<HTMLDivElement>) => void;
    handleImageViewerPointerMove: (event: ReactPointerEvent<HTMLDivElement>) => void;
    handleImageViewerPointerUp: (event: ReactPointerEvent<HTMLDivElement>) => void;
    setImageViewerZoomPercent: Dispatch<SetStateAction<number>>;
    setIsImageViewerInfoOpen: Dispatch<SetStateAction<boolean>>;
    imageViewerStageRef: RefObject<HTMLDivElement | null>;
  };
  extraction: {
    characterSummaryActiveJobs: ExtractionJobSummary[];
    characterSummaryCanClear: boolean;
    characterSummaryCanGenerate: boolean;
    characterSummaryCompletedJobs: ExtractionJobSummary[];
    characterSummaryControllingJobId: string | null;
    characterSummaryData: CharacterSummaryResponsePage | null;
    characterSummaryDefaultUpToEpisodeOrder: string | null;
    characterSummaryError: string | null;
    characterSummaryNotice: string | null;
    characterSummaryGenerationStrategy: ExtractionGenerationStrategy;
    volumeBoundary?: VolumeBoundary;
    spoilerIncludeCurrentEpisode: boolean;
    characterSummaryUpToEpisodeIndex: string;
    isCharacterSummaryClearing: boolean;
    isCharacterSummaryLoading: boolean;
    storyGuideTab: StoryGuideTab | null;
    openWorldMap: () => void;
    setWorldMapDirty: (dirty: boolean) => void;
    isCharacterSummarySubmitting: boolean;
    termsData: TermsResponsePage | null;
    extractionListControls: Record<"characters" | "terms", ExtractionListControls>;
    formatCharacterSummaryEpisodeOrder: (episodeIndex: EpisodeIndex) => string;
    handleClearCharacterSummary: () => void | Promise<void>;
    handleControlCharacterSummaryJob: (jobId: string, action: "pause" | "resume" | "cancel") => void | Promise<void>;
    handleGenerateCharacterSummary: () => void | Promise<void>;
    handleOpenCharacterSummary: () => void | Promise<void>;
    handleOpenTerms: (initialCategory?: "all" | "place") => void | Promise<void>;
    setCharacterSummaryGenerationStrategy: Dispatch<SetStateAction<ExtractionGenerationStrategy>>;
    setSpoilerIncludeCurrentEpisode: (include: boolean) => void;
    setCharacterSummaryUpToEpisodeIndex: Dispatch<SetStateAction<string>>;
  };
  bookmarks: {
    bookmarks: Bookmark[];
    isBookmarkSaving: boolean;
    isReaderBookmarksOpen: boolean;
    isShowingAllBookmarks: boolean;
    pendingBookmarkId: string | null;
    visibleBookmarks: Bookmark[];
    handleCreateBookmark: () => Promise<void>;
    handleDeleteBookmark: (bookmarkId: string) => Promise<void>;
    handleOpenBookmark: (bookmark: Bookmark) => void;
    setIsShowingAllBookmarks: Dispatch<SetStateAction<boolean>>;
  };
  preferences: {
    activeReaderSettings: NovelReaderSettingsResponse | null;
    bottomButtons: readonly ReaderBottomButton[];
    debugPageOverflow: boolean;
    isReaderExperimentalFontOpen: boolean;
    isReaderSettingsOpen: boolean;
    preferFriendlyEpisodeLabels: boolean;
    readerArticleFontFamilyCss: string;
    readerArticleFontWeight: ReaderExperimentalFontWeight | null;
    readerExperimentalFontId: ReaderExperimentalFontId;
    readerExperimentalFontLoadStatus: ReaderExperimentalFontLoadStatus;
    readerExperimentalFontWeight: ReaderExperimentalFontWeight;
    readerFontFamily: ReaderFontFamily;
    readerFontSizePx: number;
    readerLetterSpacingEm: number;
    readerTheme: ReaderTheme;
    readingMode: ReadingMode;
    reverseTapPageNavigation: boolean;
    handleBottomButtonChange: (id: ReaderBottomButton, enabled: boolean) => void;
    handleResetReaderPreferences: () => void;
    handleRetryReaderExperimentalFontLoad: () => void;
    setDebugPageOverflow: Dispatch<SetStateAction<boolean>>;
    setReaderExperimentalFontId: Dispatch<SetStateAction<ReaderExperimentalFontId>>;
    setReaderExperimentalFontWeight: Dispatch<SetStateAction<ReaderExperimentalFontWeight>>;
    setReaderFontFamily: Dispatch<SetStateAction<ReaderFontFamily>>;
    setReaderFontSizePx: Dispatch<SetStateAction<number>>;
    setReaderLetterSpacingEm: Dispatch<SetStateAction<number>>;
    setReaderTheme: Dispatch<SetStateAction<ReaderTheme>>;
    setReadingMode: Dispatch<SetStateAction<ReadingMode>>;
    setReverseTapPageNavigation: Dispatch<SetStateAction<boolean>>;
  };
  sync: {
    readerSyncConflict: ReaderSyncConflict | null;
    readerSyncConflictEpisodeLabel: string | null;
    readerSyncConflictResolutionError: string | null;
    readerSyncConflictResolutionState: ReaderSyncConflictResolutionState;
    handleApplyReaderSyncConflict: () => Promise<void>;
    handleOverwriteReaderSyncConflict: () => Promise<void>;
  };
  proofread: {
    isReaderCorrectionUnavailable: boolean;
    readerAIProofreadState: ReaderAIProofreadState;
    hasReaderAIProofread: boolean;
    isShowingReaderAIProofread: boolean;
    handleGenerateReaderAIProofread: () => void | Promise<void>;
    handleDeleteReaderAIProofread: () => void | Promise<void>;
    setIsShowingReaderAIProofread: (enabled: boolean) => void;
  };
  navigation: {
    isReaderJumpHistoryOpen: boolean;
    isReaderTocOpen: boolean;
    pendingNextEpisodeConfirmation: TocEpisode | null;
    toc: TocResponse | null;
    tocPagination: PaginationResult<TocEpisode>;
    visibleTocEpisodes: TocEpisode[];
    handleConfirmNextEpisode: () => void;
    handleNextEpisodeConfirmationBackdropClick: () => void;
    handleNextEpisodeConfirmationCloseClick: () => void;
    handleNextEpisodeConfirmationKeyDown: (event: ReactKeyboardEvent<HTMLElement>) => void;
    jumpToEpisode: (episodeIndex: EpisodeIndex, position?: number, illustrationMemoId?: string) => boolean;
    loadJumpHistory: (novelId: string, signal: AbortSignal) => Promise<ReaderJumpEntry[]>;
    readerSessionCommands: ReaderStateCommands;
    setTocPage: Dispatch<SetStateAction<number>>;
    nextEpisodeConfirmPrimaryButtonRef: RefObject<HTMLButtonElement | null>;
  };
  controls: {
    isReaderCenterMenuOpen: boolean;
    animateReaderMenuEntrance: boolean;
    isReaderPanelOpen: boolean;
    isReaderFullscreen: boolean;
    isReaderOverflowOpen: boolean;
    isReaderPseudoFullscreen: boolean;
    readerAiAssistantUnavailableMessage: string | null;
    readerCenterMenuActions: ReaderControlAction[];
    readerOverflowActions: ReaderControlAction[];
    readerVisibleActions: ReaderControlAction[];
    closeActiveReaderPanel: () => boolean;
    closeReaderPanel: () => boolean;
    setIsReaderOverflowOpen: Dispatch<SetStateAction<boolean>>;
    showReaderMenu: () => void;
    readerControlsRef: RefObject<HTMLDivElement | null>;
    readerOverflowRef: RefObject<HTMLDivElement | null>;
    readerPageIndicatorRef: RefObject<HTMLParagraphElement | null>;
    readerPanelRef: RefObject<HTMLElement | null>;
  };
  panels: {
    isReaderAiAssistantOpen: boolean;
    isReaderSelectionOpen: boolean;
    isReaderIllustrationOpen: boolean;
    isReaderMemoOpen: boolean;
    readerAiAssistantState: ReaderAiAssistantState;
    illustrations: Illustration[];
    openReaderAiAssistantPanel: () => void;
    openReaderSelectionPanel: () => void;
    setReaderAiAssistantState: Dispatch<SetStateAction<ReaderAiAssistantState>>;
  };
  viewport: {
    displayedPageNumber: number;
    isTouchDevice: boolean;
    isWebKitEngine: boolean;
    readerInfoPageLabel: string;
    totalPages: number;
    verticalLastPageReservePx: number;
    getCurrentReaderViewportPosition: () => number | null;
    handleViewportClick: (event: ReactMouseEvent<HTMLDivElement>) => void;
    handleViewportTouchCancel: () => void;
    handleViewportTouchEnd: (event: ReactTouchEvent<HTMLDivElement>) => void;
    handleViewportTouchStart: (event: ReactTouchEvent<HTMLDivElement>) => void;
    readerShellRef: RefObject<HTMLElement | null>;
    readerViewportRef: RefObject<HTMLDivElement | null>;
    selectedPositionRef: MutableRefObject<number | null>;
  };
  episode: {
    clientUpdateRequired: ApiClientUpdateRequiredEventDetail | null;
    currentNovel: NovelSummary | null;
    episode: EpisodeResponse | null;
    episodeDisplayLookup: Map<EpisodeIndex, EpisodeDisplayReference>;
    error: string | null;
    hasStableReaderEpisode: boolean;
    isEpisodeLoading: boolean;
    isReaderLoadingOverlayVisible: boolean;
    readerInfoEpisodeReferenceLabel: string;
    readerInfoEpisodeTitle: string;
    readerInfoSourceUrl: string | null;
    readerLoadingEpisodeTitle: string;
    readerNotice: string | null;
    renderedEpisodeHtml: string;
    selectedEpisodeIndex: EpisodeIndex | null;
    selectedNovelId: string | null;
    sourceNovelTitle: string;
    formatDate: (value: string | null) => string;
    setError: Dispatch<SetStateAction<string | null>>;
  };
};

function localEpisodeImagePath(src: string, novelId: string): string | null {
  try {
    const url = new URL(src, window.location.href);
    const prefix = `/api/library/novels/${encodeURIComponent(novelId)}/assets/assets/`;
    return url.origin === window.location.origin && url.pathname.startsWith(prefix) ? url.pathname : null;
  } catch {
    return null;
  }
}

export function ReaderScreen(props: ReaderScreenModel) {
  const [memoImage, setMemoImage] = useState<(EpisodeMemoImage & { novelId: string }) | null>(null);
  const [selection, setSelection] = useState<{ text: string; episode: EpisodeResponse; page: number } | null>(null);
  const {
    handleReaderSpeechPause,
    handleReaderSpeechPlay,
    handleReaderSpeechResume,
    handleResetReaderSpeechPreferences,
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
    setReaderSpeechDebugHighlight,
    setReaderSpeechEnabled,
    setReaderSpeechPreferRubyText,
    setReaderSpeechRate,
    setReaderSpeechVoiceUri,
    stopReaderSpeech,
  } = props.speech;
  const {
    closeImageViewer,
    handleImageViewerPointerDown,
    handleImageViewerPointerMove,
    handleImageViewerPointerUp,
    imageViewer,
    imageViewerStageRef,
    imageViewerWidth,
    imageViewerZoomPercent,
    openImageViewer,
    isImageViewerDragging,
    isImageViewerInfoOpen,
    setImageViewerZoomPercent,
    setIsImageViewerInfoOpen,
  } = props.imageViewer;
  const {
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
    formatCharacterSummaryEpisodeOrder,
    handleClearCharacterSummary,
    handleControlCharacterSummaryJob,
    handleGenerateCharacterSummary,
    handleOpenCharacterSummary,
    handleOpenTerms,
    isCharacterSummaryClearing,
    isCharacterSummaryLoading,
    storyGuideTab,
    openWorldMap,
    setWorldMapDirty,
    isCharacterSummarySubmitting,
    setCharacterSummaryGenerationStrategy,
    setSpoilerIncludeCurrentEpisode,
    setCharacterSummaryUpToEpisodeIndex,
    termsData,
    extractionListControls,
  } = props.extraction;
  const {
    bookmarks,
    handleCreateBookmark,
    handleDeleteBookmark,
    handleOpenBookmark,
    isBookmarkSaving,
    isReaderBookmarksOpen,
    isShowingAllBookmarks,
    pendingBookmarkId,
    setIsShowingAllBookmarks,
    visibleBookmarks,
  } = props.bookmarks;
  const {
    activeReaderSettings,
    bottomButtons,
    debugPageOverflow,
    handleBottomButtonChange,
    handleResetReaderPreferences,
    handleRetryReaderExperimentalFontLoad,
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
    setDebugPageOverflow,
    setReaderExperimentalFontId,
    setReaderExperimentalFontWeight,
    setReaderFontFamily,
    setReaderFontSizePx,
    setReaderLetterSpacingEm,
    setReaderTheme,
    setReadingMode,
    setReverseTapPageNavigation,
  } = props.preferences;
  const {
    handleApplyReaderSyncConflict,
    handleOverwriteReaderSyncConflict,
    readerSyncConflict,
    readerSyncConflictEpisodeLabel,
    readerSyncConflictResolutionError,
    readerSyncConflictResolutionState,
  } = props.sync;
  const {
    handleGenerateReaderAIProofread,
    handleDeleteReaderAIProofread,
    isReaderCorrectionUnavailable,
    readerAIProofreadState,
    hasReaderAIProofread,
    isShowingReaderAIProofread,
    setIsShowingReaderAIProofread,
  } = props.proofread;
  const {
    handleConfirmNextEpisode,
    handleNextEpisodeConfirmationBackdropClick,
    handleNextEpisodeConfirmationCloseClick,
    handleNextEpisodeConfirmationKeyDown,
    isReaderJumpHistoryOpen,
    isReaderTocOpen,
    nextEpisodeConfirmPrimaryButtonRef,
    pendingNextEpisodeConfirmation,
    jumpToEpisode,
    loadJumpHistory,
    readerSessionCommands,
    setTocPage,
    toc,
    tocPagination,
    visibleTocEpisodes,
  } = props.navigation;
  const {
    closeActiveReaderPanel,
    closeReaderPanel,
    isReaderCenterMenuOpen,
    animateReaderMenuEntrance,
    isReaderPanelOpen,
    isReaderFullscreen,
    isReaderOverflowOpen,
    isReaderPseudoFullscreen,
    readerAiAssistantUnavailableMessage,
    readerControlsRef,
    readerCenterMenuActions,
    readerOverflowActions,
    readerOverflowRef,
    readerPageIndicatorRef,
    readerPanelRef,
    readerVisibleActions,
    setIsReaderOverflowOpen,
    showReaderMenu,
  } = props.controls;
  const {
    isReaderAiAssistantOpen,
    isReaderSelectionOpen,
    isReaderIllustrationOpen,
    isReaderMemoOpen,
    openReaderAiAssistantPanel,
    openReaderSelectionPanel,
    readerAiAssistantState,
    illustrations,
    setReaderAiAssistantState,
  } = props.panels;
  const {
    displayedPageNumber,
    getCurrentReaderViewportPosition,
    handleViewportClick,
    handleViewportTouchCancel,
    handleViewportTouchEnd,
    handleViewportTouchStart,
    isTouchDevice,
    isWebKitEngine,
    readerInfoPageLabel,
    readerShellRef,
    readerViewportRef,
    selectedPositionRef,
    totalPages,
    verticalLastPageReservePx,
  } = props.viewport;
  const {
    clientUpdateRequired,
    currentNovel,
    episode,
    episodeDisplayLookup,
    error,
    formatDate,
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
    setError,
    sourceNovelTitle,
  } = props.episode;
  const readerTocPagerTopRef = useRef<HTMLElement>(null);
  const tocPagerProps = {
    currentPage: tocPagination.currentPage,
    endItemNumber: tocPagination.endItemNumber,
    label: "本文画面の話一覧",
    onPageChange: setTocPage,
    startItemNumber: tocPagination.startItemNumber,
    totalItems: tocPagination.totalItems,
    totalPages: tocPagination.totalPages
  };
  const illustrationEpisodeKey = JSON.stringify([selectedNovelId, selectedEpisodeIndex]);
  const episodeImagePath = imageViewer && episode && episode.novelId === selectedNovelId
    ? localEpisodeImagePath(imageViewer.src, episode.novelId)
    : null;
  const selectedToc = toc?.novelId === selectedNovelId ? toc : null;
  function numberedEpisodeLabel(index: EpisodeIndex) {
    const item = episodeDisplayLookup.get(index);
    return formatBoundaryLabel(item, String(item?.order ?? index));
  }
  const selectedTocEpisodePosition = selectedToc?.episodes.findIndex(
    (tocEpisode) => tocEpisode.episodeIndex === selectedEpisodeIndex
  ) ?? -1;
  const previousTocEpisode =
    selectedTocEpisodePosition > 0 ? selectedToc?.episodes[selectedTocEpisodePosition - 1] : undefined;
  const previousEpisodeIndex = previousTocEpisode?.episodeIndex ?? null;
  const selectionIsCurrent = selection !== null && selection.episode === episode &&
    selection.page === displayedPageNumber && hasStableReaderEpisode;
  const readingBoundary = volumeBoundary ? volumeBoundary.boundary : spoilerIncludeCurrentEpisode ? selectedEpisodeIndex : previousEpisodeIndex;

  useEffect(() => {
    if (isReaderSelectionOpen && !selectionIsCurrent) {
      closeActiveReaderPanel();
    }
  }, [closeActiveReaderPanel, isReaderSelectionOpen, selectionIsCurrent]);

  useEffect(() => {
    if (!storyGuideTab) return;
    const body = readerPanelRef.current?.querySelector(".reader-story-guide-body");
    if (body) body.scrollTop = 0;
  }, [readerPanelRef, storyGuideTab]);

  function askAiAboutSelection(text: string) {
    window.getSelection()?.removeAllRanges();
    const question = `${text}ってなに？`;
    setReaderAiAssistantState((current) => ({
      ...current,
      draft: current.draft.trim() ? `${current.draft}\n${question}` : question
    }));
    openReaderAiAssistantPanel();
  }

  function dismissWorkspace() {
    if (!closeReaderPanel()) return;
    readerControlsRef.current?.querySelector<HTMLButtonElement>(".reader-center-menu-button")?.focus({ preventScroll: true });
  }

  const reader = (
    <ReaderShell
      isFullscreen={isReaderFullscreen}
      isPseudoFullscreen={isReaderPseudoFullscreen}
      isWebKitEngine={isWebKitEngine}
      ref={readerShellRef}
    >
      <section className="reader-stage reader-stage-minimal reader-panel-workspace">
        <ReaderBottomControls
          controlsRef={readerControlsRef}
          isOverflowOpen={isReaderOverflowOpen}
          onToggleOverflow={() => {
            if (closeActiveReaderPanel()) setIsReaderOverflowOpen((current: boolean) => !current);
          }}
          overflowActions={readerOverflowActions}
          overflowRef={readerOverflowRef}
          visibleActions={readerVisibleActions}
        />
        {isReaderPanelOpen && !isReaderSelectionOpen ? (
          <button
            aria-hidden="true"
            className="reader-panel-workspace-backdrop"
            data-reader-panel-interactive
            onClick={dismissWorkspace}
            tabIndex={-1}
            type="button"
          />
        ) : null}
        {isReaderCenterMenuOpen ? (
          <ReaderCenterMenu
            actions={readerCenterMenuActions}
            animateEntrance={animateReaderMenuEntrance}
            episodeOrder={selectedTocEpisodePosition >= 0 ? selectedTocEpisodePosition + 1 : null}
            episodeTitle={readerInfoEpisodeTitle}
            novelAuthor={selectedToc?.author.trim() || currentNovel?.author.trim() || null}
            novelSiteName={selectedToc?.siteName.trim() || currentNovel?.siteName.trim() || null}
            novelTitle={sourceNovelTitle}
            totalEpisodes={selectedToc?.totalEpisodes ?? currentNovel?.totalEpisodes ?? null}
            notice={readerNotice}
            onClose={dismissWorkspace}
            pageLabel={readerInfoPageLabel}
            panelRef={readerPanelRef}
            sourceUrl={readerInfoSourceUrl}
          />
        ) : null}
        {isReaderJumpHistoryOpen && selectedNovelId ? (
          <ReaderFloatingPanel
            className="reader-jump-history-panel reader-overlay-panel--bookmarks"
            description="この作品で移動する直前にいた位置。ほかの端末と共有されます。"
            onClose={closeReaderPanel}
            ref={readerPanelRef}
            title="移動履歴"
          >
            <ReaderJumpHistory
              key={selectedNovelId}
              novelId={selectedNovelId}
              load={loadJumpHistory}
              episodeLabel={(index) => formatEpisodeIndexLabel(index, episodeDisplayLookup, preferFriendlyEpisodeLabels)}
              episodeTitle={(index) => {
                const item = toc?.episodes.find((entry) => entry.episodeIndex === index);
                return isTocEpisodeFetched(item) ? buildEpisodeLabel(item) : null;
              }}
              onJump={({ episodeIndex, position }) => {
                if (jumpToEpisode(episodeIndex, position)) closeReaderPanel();
              }}
            />
          </ReaderFloatingPanel>
        ) : null}
        {isReaderTocOpen ? (
          <ReaderFloatingPanel
            ariaLabel="本文画面の目次"
            className="reader-toc-panel reader-overlay-panel--toc"
            description={toc ? `${toc.title} / ${tocPagination.totalItems} 話` : "作品情報を読み込み中..."}
            onClose={closeReaderPanel}
            ref={readerPanelRef}
            title="目次"
          >
            {selectedNovelId ? (
              <ReaderNovelSearch
                formatEpisodeLabel={(episodeIndex) =>
                  formatEpisodeIndexLabel(episodeIndex, episodeDisplayLookup, preferFriendlyEpisodeLabels)
                }
                key={selectedNovelId}
                novelId={selectedNovelId}
                onRead={(match) => {
                  closeReaderPanel();
                  jumpToEpisode(match.episodeIndex, match.position);
                }}
              >
                {!toc ? (
                  <p className="message">目次を読み込み中...</p>
                ) : tocPagination.totalItems === 0 ? (
                  <p className="message">話データがありません。</p>
                ) : (
                  <>
                    <ListPaginationControls {...tocPagerProps} navRef={readerTocPagerTopRef} />
                    <div className="toc-list">
                      <VolumeEpisodes key={toc.novelId} episodes={toc.episodes} visible={visibleTocEpisodes} current={selectedEpisodeIndex}>
                      {(tocEpisode) => {
                        const isFetched = isTocEpisodeFetched(tocEpisode);
                        const statusLabel = isFetched ? (tocEpisode.updatedAt ? formatDate(tocEpisode.updatedAt) : "更新日未取得") : "未取得";

                        return (
                          <button
                            data-reader-panel-item="toc-episode"
                            data-episode-index={tocEpisode.episodeIndex}
                            key={`${tocEpisode.episodeIndex}-${tocEpisode.contentEtag}`}
                            className={`reader-panel-list-item reader-toc-entry ${
                              selectedEpisodeIndex === tocEpisode.episodeIndex ? "selected" : ""
                            } ${isFetched ? "" : "unfetched"}`}
                            disabled={!isFetched}
                            onClick={() => {
                              closeReaderPanel();
                              jumpToEpisode(tocEpisode.episodeIndex);
                            }}
                            type="button"
                          >
                            <span className="reader-panel-list-item-meta reader-toc-index">
                              {formatEpisodeIndexLabel(tocEpisode.episodeIndex, episodeDisplayLookup, preferFriendlyEpisodeLabels)}
                            </span>
                            <strong className="reader-panel-list-item-title">{tocEpisode.volumeId ? tocEpisode.title : buildEpisodeLabel(tocEpisode)}</strong>
                            <span className="reader-panel-list-item-meta reader-toc-status">{statusLabel}</span>
                          </button>
                        );
                      }}
                      </VolumeEpisodes>
                    </div>
                    {tocPagination.totalPages > 1 ? (
                      <ListPaginationControls
                        {...tocPagerProps}
                        ariaLabel="本文画面の話一覧ページ切り替え（下部）"
                        returnFocusTo={readerTocPagerTopRef}
                      />
                    ) : null}
                  </>
                )}
              </ReaderNovelSearch>
            ) : null}
          </ReaderFloatingPanel>
        ) : null}
        {isReaderBookmarksOpen ? (
          <ReaderBookmarkPanel
            bookmarks={bookmarks}
            currentEpisodeLabel={readerInfoEpisodeReferenceLabel}
            currentEpisodeTitle={readerInfoEpisodeTitle}
            episodeDisplayLookup={episodeDisplayLookup}
            isBookmarkSaving={isBookmarkSaving}
            isEpisodeLoaded={Boolean(episode)}
            isShowingAllBookmarks={isShowingAllBookmarks}
            onClose={closeReaderPanel}
            onCreateBookmark={() => {
              void handleCreateBookmark();
            }}
            onDeleteBookmark={(bookmarkId) => {
              void handleDeleteBookmark(bookmarkId);
            }}
            onOpenBookmark={handleOpenBookmark}
            onToggleAllBookmarks={() => setIsShowingAllBookmarks((current: boolean) => !current)}
            pendingBookmarkId={pendingBookmarkId}
            preferFriendlyEpisodeLabels={preferFriendlyEpisodeLabels}
            ref={readerPanelRef}
            visibleBookmarks={visibleBookmarks}
          />
        ) : null}
        {isReaderSpeechOpen ? (
          <section ref={readerPanelRef}>
            <ReaderSpeechPanel
              hasActiveChunk={readerSpeechActiveChunkIndex !== null}
              hasSpeechContent={readerSpeechChunks.length > 0}
              isPaused={isReaderSpeechPaused}
              isPlaying={isReaderSpeechPlaying}
              isSpeechSupported={isReaderSpeechSupported}
              onClose={closeReaderPanel}
              onPause={() => {
                void handleReaderSpeechPause();
              }}
              onPlay={() => {
                void handleReaderSpeechPlay();
              }}
              onReset={handleResetReaderSpeechPreferences}
              onResume={() => {
                void handleReaderSpeechResume();
              }}
              onSpeechDebugHighlightChange={setReaderSpeechDebugHighlight}
              onSpeechEnabledChange={setReaderSpeechEnabled}
              onSpeechPreferRubyTextChange={setReaderSpeechPreferRubyText}
              onSpeechRateChange={setReaderSpeechRate}
              onSpeechVoiceUriChange={setReaderSpeechVoiceUri}
              onStop={() => {
                void stopReaderSpeech();
              }}
              speechDebugHighlight={readerSpeechDebugHighlight}
              speechEnabled={readerSpeechEnabled}
              speechPreferRubyText={readerSpeechPreferRubyText}
              speechRate={readerSpeechRate}
              speechVoiceUri={readerSpeechVoiceUri}
              speechVoices={readerSpeechVoices}
            />
          </section>
        ) : null}
        {isReaderSettingsOpen ? (
          <section ref={readerPanelRef}>
            <ReaderSettingsPanel
              bottomButtons={bottomButtons}
              onBottomButtonChange={handleBottomButtonChange}
              onClose={closeReaderPanel}
              onDebugPageOverflowChange={setDebugPageOverflow}
              onHalfwidthAlnumPunctuationNormalizationChange={(enabled) =>
                readerSessionCommands.changeNovelReaderCorrection({
                  halfwidthAlnumPunctuationNormalization: enabled
                })
              }
              onTildeNormalizationChange={(enabled) =>
                readerSessionCommands.changeNovelReaderCorrection({
                  tildeNormalization: enabled
                })
              }
              onConsecutivePeriodNormalizationChange={(enabled) =>
                readerSessionCommands.changeNovelReaderCorrection({
                  consecutivePeriodNormalization: enabled
                })
              }
              onCustomReplacementsChange={(customReplacements) =>
                readerSessionCommands.changeNovelReaderCorrection({ customReplacements })
              }
              onGenerateAIProofread={() => {
                void handleGenerateReaderAIProofread();
              }}
              onDeleteAIProofread={() => {
                void handleDeleteReaderAIProofread();
              }}
              onShowingAIProofreadChange={setIsShowingReaderAIProofread}
              onHyphenDashNormalizationChange={(enabled) =>
                readerSessionCommands.changeNovelReaderCorrection({
                  hyphenDashNormalization: enabled
                })
              }
              onParenthesisNormalizationChange={(enabled) =>
                readerSessionCommands.changeNovelReaderCorrection({
                  parenthesisNormalization: enabled
                })
              }
              onQuoteNormalizationChange={(enabled) =>
                readerSessionCommands.changeNovelReaderCorrection({
                  quoteNormalization: enabled
                })
              }
              onReaderFontFamilyChange={setReaderFontFamily}
              onReaderFontSizeChange={setReaderFontSizePx}
              onReaderLetterSpacingChange={setReaderLetterSpacingEm}
              onReaderThemeChange={setReaderTheme}
              onReadingModeChange={setReadingMode}
              onReset={() => {
                if (isReaderCorrectionUnavailable) {
                  return;
                }
                handleResetReaderPreferences();
                readerSessionCommands.changeNovelReaderCorrection({
                  quoteNormalization: true,
                  hyphenDashNormalization: true,
                  parenthesisNormalization: true,
                  halfwidthAlnumPunctuationNormalization: true,
                  tildeNormalization: false,
                  consecutivePeriodNormalization: false,
                  customReplacements: []
                });
              }}
              onReverseTapPageNavigationChange={setReverseTapPageNavigation}
              debugPageOverflow={debugPageOverflow}
              halfwidthAlnumPunctuationNormalizationEnabled={
                activeReaderSettings?.correction.halfwidthAlnumPunctuationNormalization ?? true
              }
              tildeNormalizationEnabled={activeReaderSettings?.correction.tildeNormalization ?? false}
              consecutivePeriodNormalizationEnabled={
                activeReaderSettings?.correction.consecutivePeriodNormalization ?? false
              }
              customReplacements={activeReaderSettings?.correction.customReplacements ?? []}
              hyphenDashNormalizationEnabled={activeReaderSettings?.correction.hyphenDashNormalization ?? true}
              isReaderCorrectionSaving={isReaderCorrectionUnavailable}
              readerAIProofreadState={readerAIProofreadState}
              hasAIProofread={hasReaderAIProofread}
              isShowingAIProofread={isShowingReaderAIProofread}
              parenthesisNormalizationEnabled={activeReaderSettings?.correction.parenthesisNormalization ?? true}
              quoteNormalizationEnabled={activeReaderSettings?.correction.quoteNormalization ?? true}
              readerFontFamily={readerFontFamily}
              readerFontSizePx={readerFontSizePx}
              readerLetterSpacingEm={readerLetterSpacingEm}
              readerTheme={readerTheme}
              readingMode={readingMode}
              reverseTapPageNavigation={reverseTapPageNavigation}
            />
          </section>
        ) : null}
        {isShowingReaderAIProofread ? (
          <button
            aria-label="AI校正版を表示中。原文に戻す"
            className="reader-ai-proofread-badge"
            onClick={() => setIsShowingReaderAIProofread(false)}
            title="原文に戻す"
            type="button"
          >
            AI
          </button>
        ) : null}
        {isReaderExperimentalFontOpen ? (
          <section ref={readerPanelRef}>
            <ReaderExperimentalFontPanel
              loadStatus={readerExperimentalFontLoadStatus}
              onClose={closeReaderPanel}
              onReaderExperimentalFontChange={setReaderExperimentalFontId}
              onReaderExperimentalFontWeightChange={setReaderExperimentalFontWeight}
              onRetryRemoteFontLoad={handleRetryReaderExperimentalFontLoad}
              previewFontFamilyCss={readerArticleFontFamilyCss}
              previewFontWeight={readerArticleFontWeight}
              readerExperimentalFontId={readerExperimentalFontId}
              readerExperimentalFontWeight={readerExperimentalFontWeight}
            />
          </section>
        ) : null}
        {storyGuideTab ? (
          <ReaderFloatingPanel
            bodyClassName="reader-story-guide-body"
            className="reader-overlay-panel--character"
            onClose={dismissWorkspace}
            ref={readerPanelRef}
            title="作品ガイド"
          >
            <ReaderExtractionTabs
              activeView={storyGuideTab}
              onChange={(view) => {
                if (view === storyGuideTab) return;
                if (view === "characters") void handleOpenCharacterSummary();
                else if (view === "terms") void handleOpenTerms("all");
                else openWorldMap();
              }}
            />
            <div className="reader-story-guide-content" role="tabpanel" id="guide-content" aria-labelledby={`guide-tab-${storyGuideTab}`}>
              {storyGuideTab === "characters" ? (
                <ReaderCharacterSummaryPanel
                  activeJobs={characterSummaryActiveJobs}
                  canClear={characterSummaryCanClear}
                  canGenerate={characterSummaryCanGenerate}
                  completedJobs={characterSummaryCompletedJobs}
                  controllingJobId={characterSummaryControllingJobId}
                  data={characterSummaryData}
                  listControls={extractionListControls.characters}
                  formatBoundaryLabel={numberedEpisodeLabel}
                  boundaryEpisode={selectedToc?.episodes[Number(characterSummaryDefaultUpToEpisodeOrder) - 1]}
                  defaultUpToEpisodeOrder={characterSummaryDefaultUpToEpisodeOrder}
                  error={characterSummaryError}
                  formatEpisodeOrderLabel={formatCharacterSummaryEpisodeOrder}
                  isClearing={isCharacterSummaryClearing}
                  volume={volumeBoundary}
                  includeCurrentEpisode={spoilerIncludeCurrentEpisode}
                  isLoading={isCharacterSummaryLoading}
                  isSubmitting={isCharacterSummarySubmitting}
                  notice={characterSummaryNotice}
                  onClear={handleClearCharacterSummary}
                  onControlJob={handleControlCharacterSummaryJob}
                  onIncludeCurrentEpisodeChange={setSpoilerIncludeCurrentEpisode}
                  onRequestedGenerationStrategyChange={setCharacterSummaryGenerationStrategy}
                  onRequestedUpToEpisodeIndexChange={setCharacterSummaryUpToEpisodeIndex}
                  onSubmit={handleGenerateCharacterSummary}
                  requestedGenerationStrategy={characterSummaryGenerationStrategy}
                  requestedUpToEpisodeIndex={characterSummaryUpToEpisodeIndex}
                />
              ) : storyGuideTab === "terms" ? (
                <ReaderTermListPanel
                  listControls={extractionListControls.terms}
                  activeJobs={characterSummaryActiveJobs}
                  canClear={characterSummaryCanClear}
                  canGenerate={characterSummaryCanGenerate}
                  completedJobs={characterSummaryCompletedJobs}
                  controllingJobId={characterSummaryControllingJobId}
                  data={termsData}
                  formatBoundaryLabel={numberedEpisodeLabel}
                  boundaryEpisode={selectedToc?.episodes[Number(characterSummaryDefaultUpToEpisodeOrder) - 1]}
                  defaultUpToEpisodeOrder={characterSummaryDefaultUpToEpisodeOrder}
                  error={characterSummaryError}
                  formatEpisodeOrderLabel={formatCharacterSummaryEpisodeOrder}
                  isClearing={isCharacterSummaryClearing}
                  volume={volumeBoundary}
                  includeCurrentEpisode={spoilerIncludeCurrentEpisode}
                  isLoading={isCharacterSummaryLoading}
                  isSubmitting={isCharacterSummarySubmitting}
                  notice={characterSummaryNotice}
                  onClear={handleClearCharacterSummary}
                  onControlJob={handleControlCharacterSummaryJob}
                  onIncludeCurrentEpisodeChange={setSpoilerIncludeCurrentEpisode}
                  onRequestedGenerationStrategyChange={setCharacterSummaryGenerationStrategy}
                  onRequestedUpToEpisodeIndexChange={setCharacterSummaryUpToEpisodeIndex}
                  onSubmit={handleGenerateCharacterSummary}
                  requestedGenerationStrategy={characterSummaryGenerationStrategy}
                  requestedUpToEpisodeIndex={characterSummaryUpToEpisodeIndex}
                />
              ) : selectedNovelId && selectedEpisodeIndex ? (
                <WorldMapPanel
                  episodes={selectedToc?.episodes}
                  episodeIndex={selectedEpisodeIndex}
                  boundaryEpisodeIndex={readingBoundary}
                  isFirstEpisode={selectedTocEpisodePosition === 0}
                  volume={volumeBoundary}
                  includeCurrentEpisode={spoilerIncludeCurrentEpisode}
                  onIncludeCurrentEpisodeChange={setSpoilerIncludeCurrentEpisode}
                  key={selectedNovelId}
                  novelId={selectedNovelId}
                  onDirtyChange={setWorldMapDirty}
                  onOpenImage={openImageViewer}
                  onOpenTerms={() => void handleOpenTerms("place")}
                />
              ) : <p className="message">地図の参照対象となる話がありません。</p>}
            </div>
          </ReaderFloatingPanel>
        ) : null}
        {isReaderMemoOpen && selectedNovelId ? (
          <MemoDialog
            episodes={selectedToc?.episodes}
            key={selectedNovelId}
            novelId={selectedNovelId}
            onClose={closeActiveReaderPanel}
            onJumpToEpisode={jumpToEpisode}
            referenceEpisode={selectedEpisodeIndex ? {
              index: selectedEpisodeIndex,
              label: numberedEpisodeLabel(selectedEpisodeIndex)
            } : undefined}
          />
        ) : null}
        {isReaderSelectionOpen && selectionIsCurrent ? (
          <ReaderPanelWorkspaceContext.Provider value={null}>
            <ReaderSelectionPanel
              boundary={readingBoundary}
              canAskAi={!readerAiAssistantUnavailableMessage}
              key={JSON.stringify([selection.episode.novelId, readingBoundary, selection.text])}
              novelId={selection.episode.novelId}
              onAskAi={() => askAiAboutSelection(selection.text)}
              onClose={() => {
                window.getSelection()?.removeAllRanges();
                closeReaderPanel();
                readerViewportRef.current?.focus({ preventScroll: true });
              }}
              panelRef={readerPanelRef}
              text={selection.text}
            />
          </ReaderPanelWorkspaceContext.Provider>
        ) : null}
        {isReaderAiAssistantOpen ? (
          <section ref={readerPanelRef}>
            <ReaderAiAssistantPanel
              assistantState={readerAiAssistantState}
              currentEpisodeIndex={selectedEpisodeIndex}
              previousEpisodeIndex={previousEpisodeIndex}
              episodeOrder={(index) => episodeDisplayLookup.get(index)?.order}
              disabledReason={readerAiAssistantUnavailableMessage}
              formatEpisodeOrderLabel={formatCharacterSummaryEpisodeOrder}
              getCurrentPosition={() => getCurrentReaderViewportPosition() ?? selectedPositionRef.current ?? 0}
              volume={volumeBoundary}
              includeCurrentEpisode={spoilerIncludeCurrentEpisode}
              novelId={selectedNovelId}
              onAssistantStateChange={setReaderAiAssistantState}
              onIncludeCurrentEpisodeChange={setSpoilerIncludeCurrentEpisode}
              onClose={closeReaderPanel}
            />
          </section>
        ) : null}
        {isReaderIllustrationOpen && selectedNovelId && selectedEpisodeIndex ? (
          <IllustrationDialog
            key={JSON.stringify([illustrationEpisodeKey, previousEpisodeIndex])}
            episodeIndex={selectedEpisodeIndex}
            novelId={selectedNovelId}
            onClose={closeActiveReaderPanel}
            sourceContentEtag={episode?.sourceContentEtag}
            getTarget={() => hasStableReaderEpisode && episode?.sourceContentEtag ? getIllustrationTarget(readerViewportRef.current, episode.sourceContentEtag, readingMode) : null}
            illustrations={illustrations}
            previousEpisodeFetched={isTocEpisodeFetched(previousTocEpisode)}
            previousEpisodeIndex={previousEpisodeIndex}
          />
        ) : null}
        {readerNotice && !isReaderCenterMenuOpen ? <p className="reader-notice" role="status">{readerNotice}</p> : null}
        {clientUpdateRequired ? (
          <div className="client-update-required-backdrop">
            <section aria-label="アプリの更新が必要です" aria-modal="true" className="overlay overlay--dialog client-update-required" role="alertdialog">
              <div className="client-update-required-header">
                <p className="client-update-required-title">アプリの更新が必要です</p>
              </div>
              <p className="client-update-required-body">バージョンアップしました。アプリを再読み込みしてください。</p>
              <div className="reader-actions client-update-required-actions">
                <button className="btn btn--primary" onClick={() => window.location.reload()} type="button">
                  再読み込み
                </button>
              </div>
            </section>
          </div>
        ) : null}
        {pendingNextEpisodeConfirmation && !readerSyncConflict ? (
          // biome-ignore lint/a11y/noStaticElementInteractions: backdrop is pointer-only; keyboard users have the visible close button and Escape.
          // biome-ignore lint/a11y/useKeyWithClickEvents: backdrop is pointer-only; keyboard users have the visible close button and Escape.
          <div className="reader-next-episode-confirm-backdrop" onClick={handleNextEpisodeConfirmationBackdropClick}>
            <section
              aria-label="次の話へ移動"
              aria-live="polite"
              aria-modal="true"
              className="overlay overlay--dialog reader-next-episode-confirm"
              onClick={(event) => event.stopPropagation()}
              onKeyDown={handleNextEpisodeConfirmationKeyDown}
              role="alertdialog"
              style={{ position: "relative", zIndex: 1 }}
            >
              <div className="reader-next-episode-confirm-header">
                <p className="reader-next-episode-confirm-title">次の話へ進みますか？</p>
                <button
                  aria-label="次の話への移動を閉じる"
                  className="icon-btn icon-btn--close reader-next-episode-confirm-close"
                  onClick={handleNextEpisodeConfirmationCloseClick}
                  type="button"
                >
                  ×
                </button>
              </div>
              <p className="reader-next-episode-confirm-body">「{pendingNextEpisodeConfirmation.title}」を開きます。</p>
              <div className="reader-actions reader-next-episode-confirm-actions">
                <button className="btn btn--primary" ref={nextEpisodeConfirmPrimaryButtonRef} onClick={handleConfirmNextEpisode} type="button">
                  進む
                </button>
              </div>
            </section>
          </div>
        ) : null}
        {readerSyncConflict ? (
          <ReaderSyncConflictPanel
            canOverwrite={hasStableReaderEpisode}
            episodeLabel={readerSyncConflictEpisodeLabel}
            formatDate={formatDate}
            onApply={handleApplyReaderSyncConflict}
            onOverwrite={() => {
              void handleOverwriteReaderSyncConflict();
            }}
            overwriteDisabledReason={hasStableReaderEpisode ? null : "本文の読み込み完了後に上書きできます。"}
            resolutionError={readerSyncConflictResolutionError}
            resolutionState={readerSyncConflictResolutionState}
            serverState={readerSyncConflict.serverState}
          />
        ) : null}
        {error ? (
          <section aria-label="本文画面のエラー" className="reader-error-alert" data-reader-panel-interactive role="alert">
            <p>{error}</p>
            <button aria-label="エラーを閉じる" onClick={() => setError(null)} type="button">
              ×
            </button>
          </section>
        ) : null}

        <ReaderPager
          articleFontFamilyCss={readerArticleFontFamilyCss}
          articleFontWeight={readerArticleFontWeight}
          displayedPageNumber={displayedPageNumber}
          episode={episode}
          isEpisodeLoading={isEpisodeLoading}
          isFullscreen={isReaderFullscreen}
          isLoadingOverlayVisible={isReaderLoadingOverlayVisible}
          isTouchDevice={isTouchDevice}
          letterSpacingEm={readerLetterSpacingEm}
          loadingEpisodeTitle={readerLoadingEpisodeTitle}
          loadingNovelTitle={sourceNovelTitle}
          onUseSelection={(text) => {
            if (episode && hasStableReaderEpisode) {
              setSelection({ text, episode, page: displayedPageNumber });
              openReaderSelectionPanel();
            }
          }}
          onViewportClick={handleViewportClick}
          onViewportTouchCancel={handleViewportTouchCancel}
          onViewportTouchEnd={handleViewportTouchEnd}
          onViewportTouchStart={handleViewportTouchStart}
          pageIndicatorRef={readerPageIndicatorRef}
          readerFontSizePx={readerFontSizePx}
          readingMode={readingMode}
          renderedEpisodeHtml={renderedEpisodeHtml}
          totalPages={totalPages}
          verticalLastPageReservePx={verticalLastPageReservePx}
          viewportRef={readerViewportRef}
        />
        {memoImage && memoImage.novelId === selectedNovelId ? (
          <ReaderPanelWorkspaceContext.Provider value={null}>
            <MemoDialog episodes={selectedToc?.novelId === memoImage.novelId ? selectedToc.episodes : undefined} novelId={memoImage.novelId} episodeImage={memoImage} onClose={() => setMemoImage(null)} />
          </ReaderPanelWorkspaceContext.Provider>
        ) : null}
        {imageViewer ? (
          <ReaderImageViewer
            imageViewer={imageViewer}
            imageViewerWidth={imageViewerWidth}
            isDragging={isImageViewerDragging}
            isInfoOpen={isImageViewerInfoOpen}
            onClose={closeImageViewer}
            onPasteToMemo={episode && episodeImagePath ? () => {
              closeActiveReaderPanel();
              setMemoImage({
                novelId: episode.novelId,
                episodeIndex: episode.episodeIndex,
                imageUrl: episodeImagePath,
                caption: `${numberedEpisodeLabel(episode.episodeIndex)}より`
              });
            } : undefined}
            onInfoOpenChange={setIsImageViewerInfoOpen}
            onPointerDown={handleImageViewerPointerDown}
            onPointerMove={handleImageViewerPointerMove}
            onPointerUp={handleImageViewerPointerUp}
            onZoomPercentChange={setImageViewerZoomPercent}
            stageRef={imageViewerStageRef}
            zoomPercent={imageViewerZoomPercent}
          />
        ) : null}
      </section>
    </ReaderShell>
  );

  return (
    <ReaderPanelWorkspaceContext.Provider value={{ isHome: isReaderCenterMenuOpen, showMenu: showReaderMenu }}>
      {reader}
    </ReaderPanelWorkspaceContext.Provider>
  );
}
