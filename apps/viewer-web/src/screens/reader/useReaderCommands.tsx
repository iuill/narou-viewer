import {
  type Dispatch,
  type MouseEvent as ReactMouseEvent,
  type KeyboardEvent as ReactKeyboardEvent,
  type RefObject,
  type SetStateAction,
  type TouchEvent as ReactTouchEvent,
  useCallback,
  useEffect,
  useRef
} from "react";
import type { ReaderBottomButton } from "../../features/reader/bottomButtons";
import {
  getReaderTouchGestureStart,
  hasActiveTextSelection,
  isReaderTouchTap,
  READER_EDGE_TAP_MAX_DURATION_MS,
  type ReaderPageMoveDirections,
  type ReaderTouchGesture,
  resolveReaderEdgeNavigationDirection,
  resolveReaderTouchNavigationDirection
} from "../../features/reader/gestureNavigation";
import type { Bookmark, ReadingMode, TocEpisode } from "../../features/reader/types";
import type { ReaderSessionCommands } from "../../features/reader/useReaderSessionCommands";
import type { ReaderPanelView } from "../../hooks/useReaderPanels";
import { DEFAULT_READER_LOCAL_PREFERENCES } from "../../readerPreferences";
import { useReaderControlActions } from "./useReaderControlActions";

type ScreenMode = "library" | "reader";

const READER_MENU_SINGLE_CLICK_DELAY_MS = 500;

function isReaderMenuTapTarget(target: EventTarget): boolean {
  return target instanceof Element && !target.closest("ruby, img, a, button, [data-reader-panel-interactive]");
}

function isTocEpisodeFetched(episode: TocEpisode | null | undefined): episode is TocEpisode {
  return Boolean(episode && (!episode.bodyStatus || episode.bodyStatus === "complete"));
}

type UseReaderCommandsOptions = {
  bottomButtons: readonly ReaderBottomButton[];
  isReaderCenterMenuOpen: boolean;
  canMoveForwardReaderPage: boolean;
  canOpenNextEpisode: boolean;
  canOpenPreviousEpisode: boolean;
  canUseNextPageButton: boolean;
  canUsePreviousPageButton: boolean;
  canUseReaderPageActions: boolean;
  closeReaderPanel: () => boolean;
  edgeTapPageMoveDirections: ReaderPageMoveDirections;
  episode: unknown;
  episodeContentEtag: string | null;
  handleCreateBookmark: () => Promise<void>;
  handleOpenStoryGuide: () => void | Promise<void>;
  handleReturnToLibrary: () => void | Promise<void>;
  handleToggleReaderFullscreen: () => void | Promise<void>;
  hasUnlistedEpisodes: boolean;
  isBookmarkSaving: boolean;
  isStoryGuideOpen: boolean;
  isEpisodeLoading: boolean;
  isReaderAiAssistantAvailable: boolean;
  isReaderAiAssistantOpen: boolean;
  isReaderIllustrationOpen: boolean;
  isReaderMemoOpen: boolean;
  isReaderAiAssistantUnavailableMessage: string | null;
  isReaderBookmarksOpen: boolean;
  isReaderExperimentalFontOpen: boolean;
  isReaderFullscreen: boolean;
  isReaderKeyboardPagingBlocked: boolean;
  isReaderModalOpen: boolean;
  isReaderSettingsOpen: boolean;
  isReaderSpeechOpen: boolean;
  isReaderSpeechPaused: boolean;
  isReaderSpeechPlaying: boolean;
  isReaderJumpHistoryOpen: boolean;
  isReaderTocOpen: boolean;
  isTouchDevice: boolean;
  movePage: (direction: -1 | 1) => void;
  nextEpisode: TocEpisode | null;
  nextEpisodeConfirmPrimaryButtonRef: RefObject<HTMLButtonElement | null>;
  nextEpisodeConfirmReturnFocusRef: RefObject<HTMLElement | null>;
  pageMoveDirections: ReaderPageMoveDirections;
  pendingNextEpisodeConfirmation: TocEpisode | null;
  previousEpisode: TocEpisode | null;
  jumpToEpisode: (episodeIndex: Bookmark["episodeIndex"], position: number) => boolean;
  readerCommands: ReaderSessionCommands;
  readerControlViewportWidth: number;
  readerForwardPageDirection: -1 | 1;
  readingMode: ReadingMode;
  readerPageIndicatorWidth: number;
  readerViewportRef: RefObject<HTMLDivElement | null>;
  screenMode: ScreenMode;
  setIsReaderOverflowOpen: Dispatch<SetStateAction<boolean>>;
  setPendingNextEpisodeConfirmation: Dispatch<SetStateAction<TocEpisode | null>>;
  setReaderNotice: Dispatch<SetStateAction<string | null>>;
  setReaderSpeechDebugHighlight: Dispatch<SetStateAction<boolean>>;
  setReaderSpeechEnabled: Dispatch<SetStateAction<boolean>>;
  setReaderSpeechPreferRubyText: Dispatch<SetStateAction<boolean>>;
  setReaderSpeechRate: Dispatch<SetStateAction<number>>;
  setReaderSpeechVoiceUri: Dispatch<SetStateAction<string | null>>;
  stopReaderSpeech: (options?: { notice?: string | null }) => Promise<void>;
  toggleReaderPanel: (panel: Exclude<ReaderPanelView, "story-guide">) => void;
};

export function useReaderCommands({
  bottomButtons,
  isReaderCenterMenuOpen,
  canMoveForwardReaderPage,
  canOpenNextEpisode,
  canOpenPreviousEpisode,
  canUseNextPageButton,
  canUsePreviousPageButton,
  canUseReaderPageActions,
  closeReaderPanel,
  edgeTapPageMoveDirections,
  episode,
  episodeContentEtag,
  handleCreateBookmark,
  handleOpenStoryGuide,
  handleReturnToLibrary,
  handleToggleReaderFullscreen,
  hasUnlistedEpisodes,
  isBookmarkSaving,
  isStoryGuideOpen,
  isEpisodeLoading,
  isReaderAiAssistantAvailable,
  isReaderAiAssistantOpen,
  isReaderIllustrationOpen,
  isReaderMemoOpen,
  isReaderAiAssistantUnavailableMessage,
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
  movePage,
  nextEpisode,
  nextEpisodeConfirmPrimaryButtonRef,
  nextEpisodeConfirmReturnFocusRef,
  pageMoveDirections,
  pendingNextEpisodeConfirmation,
  previousEpisode,
  jumpToEpisode,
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
}: UseReaderCommandsOptions) {
  const pendingReaderMenuClickRef = useRef<number | undefined>(undefined);
  const readerTouchGestureRef = useRef<ReaderTouchGesture | null>(null);
  const readerTouchTextSelectionGestureRef = useRef(false);
  const pendingReaderTouchNavigationRef = useRef<number | null>(null);
  const pendingReaderTouchSelectionCandidateRef = useRef(false);
  const closeNextEpisodeConfirmation = useCallback((options?: { restoreFocus?: boolean }) => {
    setPendingNextEpisodeConfirmation(null);
    if (options?.restoreFocus) {
      window.requestAnimationFrame(() => {
        nextEpisodeConfirmReturnFocusRef.current?.focus();
      });
    }
  }, [nextEpisodeConfirmReturnFocusRef, setPendingNextEpisodeConfirmation]);

  const openNextEpisodeConfirmation = useCallback((targetEpisode: TocEpisode) => {
    nextEpisodeConfirmReturnFocusRef.current =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;
    if (!closeReaderPanel()) return;
    setPendingNextEpisodeConfirmation(targetEpisode);
  }, [closeReaderPanel, nextEpisodeConfirmReturnFocusRef, setPendingNextEpisodeConfirmation]);

  const handleConfirmNextEpisode = useCallback(() => {
    const targetEpisode = pendingNextEpisodeConfirmation;
    if (!targetEpisode) {
      return;
    }
    setPendingNextEpisodeConfirmation(null);
    if (!isTocEpisodeFetched(targetEpisode)) {
      setReaderNotice("次の話はまだ本文が取得されていません。再開して取得してください。");
      return;
    }
    setIsReaderOverflowOpen(false);
    readerCommands.openEpisode(targetEpisode.episodeIndex);
  }, [pendingNextEpisodeConfirmation, readerCommands, setIsReaderOverflowOpen, setPendingNextEpisodeConfirmation, setReaderNotice]);

  const handleNextEpisodeConfirmationBackdropClick = useCallback(() => {
    closeNextEpisodeConfirmation({ restoreFocus: true });
  }, [closeNextEpisodeConfirmation]);

  const handleNextEpisodeConfirmationCloseClick = useCallback(() => {
    closeNextEpisodeConfirmation({ restoreFocus: true });
  }, [closeNextEpisodeConfirmation]);

  const handleNextEpisodeConfirmationKeyDown = useCallback(
    (event: ReactKeyboardEvent<HTMLElement>) => {
      if (event.key === "Escape") {
        event.preventDefault();
        closeNextEpisodeConfirmation({ restoreFocus: true });
        return;
      }

      if (event.key !== "Tab") {
        return;
      }

      const focusableElements = Array.from(
        event.currentTarget.querySelectorAll<HTMLElement>(
          'button:not(:disabled), [href], input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])'
        )
      );
      if (focusableElements.length === 0) {
        return;
      }

      const firstElement = focusableElements[0];
      const lastElement = focusableElements[focusableElements.length - 1];
      if (event.shiftKey && document.activeElement === firstElement) {
        event.preventDefault();
        lastElement.focus();
      } else if (!event.shiftKey && document.activeElement === lastElement) {
        event.preventDefault();
        firstElement.focus();
      }
    },
    [closeNextEpisodeConfirmation]
  );

  useEffect(() => {
    if (!pendingNextEpisodeConfirmation) {
      return;
    }

    const frameId = window.requestAnimationFrame(() => {
      nextEpisodeConfirmPrimaryButtonRef.current?.focus();
    });
    return () => {
      window.cancelAnimationFrame(frameId);
    };
  }, [nextEpisodeConfirmPrimaryButtonRef, pendingNextEpisodeConfirmation]);

  const handleOpenBookmark = useCallback((bookmark: Bookmark) => {
    closeReaderPanel();
    jumpToEpisode(bookmark.episodeIndex, bookmark.position);
  }, [closeReaderPanel, jumpToEpisode]);

  const handleEpisodeMove = useCallback((direction: -1 | 1) => {
    if (isReaderModalOpen) {
      return;
    }

    const targetEpisode = direction < 0 ? previousEpisode : nextEpisode;
    if (!isTocEpisodeFetched(targetEpisode)) {
      return;
    }

    setIsReaderOverflowOpen(false);
    readerCommands.openEpisode(targetEpisode.episodeIndex);
  }, [isReaderModalOpen, nextEpisode, previousEpisode, readerCommands, setIsReaderOverflowOpen]);

  const handlePageMove = useCallback((direction: -1 | 1) => {
    if (!canUseReaderPageActions) {
      return;
    }

    if (direction === readerForwardPageDirection && !canMoveForwardReaderPage) {
      if (nextEpisode && !canOpenNextEpisode) {
        setReaderNotice("次の話はまだ本文が取得されていません。再開して取得してください。");
        return;
      }

      if (nextEpisode) {
        openNextEpisodeConfirmation(nextEpisode);
        return;
      }

      if (hasUnlistedEpisodes) {
        setReaderNotice("続きの話はまだ取得されていません。再開して取得してください。");
        return;
      }

      setReaderNotice("最終話の最終ページに到達しました。");
      return;
    }

    movePage(direction);
  }, [
    canMoveForwardReaderPage,
    canOpenNextEpisode,
    canUseReaderPageActions,
    hasUnlistedEpisodes,
    movePage,
    nextEpisode,
    openNextEpisodeConfirmation,
    readerForwardPageDirection,
    setReaderNotice
  ]);

  const hasReaderViewportTextSelection = useCallback(
    (viewport: HTMLDivElement): boolean => hasActiveTextSelection(document.getSelection(), viewport),
    []
  );

  const cancelPendingReaderMenuClick = useCallback(() => {
    window.clearTimeout(pendingReaderMenuClickRef.current);
    pendingReaderMenuClickRef.current = undefined;
  }, []);

  useEffect(() => {
    if (!canUseReaderPageActions || isTouchDevice || !episode) {
      return;
    }
    window.addEventListener("pointerdown", cancelPendingReaderMenuClick, true);
    window.addEventListener("keydown", cancelPendingReaderMenuClick, true);
    return () => {
      cancelPendingReaderMenuClick();
      window.removeEventListener("pointerdown", cancelPendingReaderMenuClick, true);
      window.removeEventListener("keydown", cancelPendingReaderMenuClick, true);
    };
  }, [canUseReaderPageActions, cancelPendingReaderMenuClick, episode, isTouchDevice]);

  const handleViewportClick = useCallback(
    (event: ReactMouseEvent<HTMLDivElement>) => {
      cancelPendingReaderMenuClick();
      const viewport = event.currentTarget;
      if (event.defaultPrevented || hasReaderViewportTextSelection(viewport)) {
        return;
      }

      const rect = viewport.getBoundingClientRect();
      const direction = resolveReaderEdgeNavigationDirection({
        viewportLeft: rect.left,
        viewportWidth: rect.width,
        clientX: event.clientX,
        pageMoveDirections: edgeTapPageMoveDirections
      });

      if (direction !== null) {
        handlePageMove(direction);
      } else if (event.detail === 1 && canUseReaderPageActions && isReaderMenuTapTarget(event.target)) {
        // Let a second press reach the text before opening the menu over it.
        pendingReaderMenuClickRef.current = window.setTimeout(() => {
          pendingReaderMenuClickRef.current = undefined;
          if (viewport.isConnected && !hasReaderViewportTextSelection(viewport)) {
            toggleReaderPanel("center-menu");
          }
        }, READER_MENU_SINGLE_CLICK_DELAY_MS);
      }
    },
    [canUseReaderPageActions, cancelPendingReaderMenuClick, edgeTapPageMoveDirections, handlePageMove, hasReaderViewportTextSelection, toggleReaderPanel]
  );

  const cancelPendingReaderTouchNavigation = useCallback(() => {
    const pendingId = pendingReaderTouchNavigationRef.current;
    if (pendingId !== null) {
      window.cancelAnimationFrame(pendingId);
      pendingReaderTouchNavigationRef.current = null;
    }
    pendingReaderTouchSelectionCandidateRef.current = false;
  }, []);

  const markReaderTouchTextSelectionGesture = useCallback(() => {
    const touchGesture = readerTouchGestureRef.current;
    const isCurrentLongPress =
      touchGesture !== null && Date.now() - touchGesture.startTimeMs >= READER_EDGE_TAP_MAX_DURATION_MS;
    const isPendingLongPress =
      pendingReaderTouchNavigationRef.current !== null && pendingReaderTouchSelectionCandidateRef.current;

    if (isCurrentLongPress || isPendingLongPress) {
      readerTouchTextSelectionGestureRef.current = true;
    }
  }, []);

  // biome-ignore lint/correctness/useExhaustiveDependencies: touch selection listeners intentionally follow reader touch/content state.
  useEffect(() => {
    if (screenMode !== "reader" || !isTouchDevice) {
      return;
    }

    const viewport = readerViewportRef.current;
    if (!viewport) {
      return;
    }

    const onSelectionChange = () => {
      if (
        (readerTouchGestureRef.current || pendingReaderTouchNavigationRef.current !== null) &&
        hasReaderViewportTextSelection(viewport)
      ) {
        readerTouchTextSelectionGestureRef.current = true;
      }
    };

    viewport.addEventListener("selectstart", markReaderTouchTextSelectionGesture);
    document.addEventListener("selectionchange", onSelectionChange);

    return () => {
      cancelPendingReaderTouchNavigation();
      viewport.removeEventListener("selectstart", markReaderTouchTextSelectionGesture);
      document.removeEventListener("selectionchange", onSelectionChange);
    };
  }, [screenMode, isTouchDevice, episodeContentEtag]);

  const handleViewportTouchStart = useCallback((event: ReactTouchEvent<HTMLDivElement>) => {
    cancelPendingReaderTouchNavigation();
    readerTouchGestureRef.current = getReaderTouchGestureStart({
      firstTouch: event.touches[0],
      touchCount: event.touches.length
    });
    readerTouchTextSelectionGestureRef.current = hasReaderViewportTextSelection(event.currentTarget);
  }, [cancelPendingReaderTouchNavigation, hasReaderViewportTextSelection]);

  const handleViewportTouchEnd = useCallback(
    (event: ReactTouchEvent<HTMLDivElement>) => {
      const touchGesture = readerTouchGestureRef.current;
      readerTouchGestureRef.current = null;
      if (!touchGesture) {
        readerTouchTextSelectionGestureRef.current = false;
        return;
      }
      if (hasReaderViewportTextSelection(event.currentTarget)) {
        readerTouchTextSelectionGestureRef.current = false;
        return;
      }
      const changedTouch = event.changedTouches[0];
      if (!changedTouch) {
        readerTouchTextSelectionGestureRef.current = false;
        return;
      }
      const rect = event.currentTarget.getBoundingClientRect();
      const viewport = event.currentTarget;
      const endTouch = {
        clientX: changedTouch.clientX,
        clientY: changedTouch.clientY
      };
      const touchEndTimeMs = Date.now();
      const canOpenMenuFromTarget = !event.defaultPrevented && isReaderMenuTapTarget(event.target);

      cancelPendingReaderTouchNavigation();
      pendingReaderTouchSelectionCandidateRef.current =
        touchEndTimeMs - touchGesture.startTimeMs >= READER_EDGE_TAP_MAX_DURATION_MS;
      const pendingId = window.requestAnimationFrame(() => {
        if (pendingReaderTouchNavigationRef.current !== pendingId) {
          return;
        }
        pendingReaderTouchNavigationRef.current = null;
        pendingReaderTouchSelectionCandidateRef.current = false;
        const isTextSelectionGesture =
          readerTouchTextSelectionGestureRef.current || hasReaderViewportTextSelection(viewport);
        readerTouchTextSelectionGestureRef.current = false;
        const direction = resolveReaderTouchNavigationDirection({
          touchGesture,
          endTouch,
          isTextSelectionGesture,
          nowMs: touchEndTimeMs,
          viewportLeft: rect.left,
          viewportWidth: rect.width,
          swipePageMoveDirections: pageMoveDirections,
          tapPageMoveDirections: edgeTapPageMoveDirections
        });

        if (direction !== null) {
          handlePageMove(direction);
        } else if (
          canUseReaderPageActions && !isTextSelectionGesture && canOpenMenuFromTarget &&
          isReaderTouchTap(touchGesture, endTouch, touchEndTimeMs)
        ) {
          toggleReaderPanel("center-menu");
        }
      });
      pendingReaderTouchNavigationRef.current = pendingId;
    },
    [
      canUseReaderPageActions,
      cancelPendingReaderTouchNavigation,
      edgeTapPageMoveDirections,
      handlePageMove,
      hasReaderViewportTextSelection,
      pageMoveDirections,
      toggleReaderPanel
    ]
  );

  const handleViewportTouchCancel = useCallback(() => {
    cancelPendingReaderTouchNavigation();
    readerTouchGestureRef.current = null;
    readerTouchTextSelectionGestureRef.current = false;
  }, [cancelPendingReaderTouchNavigation]);

  useEffect(() => {
    if (screenMode !== "reader" || isReaderKeyboardPagingBlocked || isReaderModalOpen) {
      return;
    }

    const onKeyDown = (event: KeyboardEvent) => {
      const target = event.target;
      if (
        event.defaultPrevented ||
        (target instanceof Element &&
          target.closest('input, select, textarea, [contenteditable="true"], [role="slider"]'))
      ) {
        return;
      }

      if (event.key === "ArrowLeft") {
        event.preventDefault();
        handlePageMove(pageMoveDirections.previous);
      } else if (event.key === "ArrowRight") {
        event.preventDefault();
        handlePageMove(pageMoveDirections.next);
      }
    };

    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [screenMode, isReaderKeyboardPagingBlocked, isReaderModalOpen, pageMoveDirections, handlePageMove]);

  const handleResetReaderSpeechPreferences = useCallback(() => {
    setReaderSpeechEnabled(DEFAULT_READER_LOCAL_PREFERENCES.speechEnabled);
    setReaderSpeechRate(DEFAULT_READER_LOCAL_PREFERENCES.speechRate);
    setReaderSpeechVoiceUri(DEFAULT_READER_LOCAL_PREFERENCES.speechVoiceUri);
    setReaderSpeechPreferRubyText(DEFAULT_READER_LOCAL_PREFERENCES.speechPreferRubyText);
    setReaderSpeechDebugHighlight(DEFAULT_READER_LOCAL_PREFERENCES.speechDebugHighlight);
    void stopReaderSpeech({ notice: "読み上げ設定を初期化しました。" });
  }, [
    setReaderSpeechDebugHighlight,
    setReaderSpeechEnabled,
    setReaderSpeechPreferRubyText,
    setReaderSpeechRate,
    setReaderSpeechVoiceUri,
    stopReaderSpeech
  ]);

  const { readerCenterMenuActions, readerOverflowActions, readerVisibleActions } = useReaderControlActions({
    bottomButtons,
    isReaderCenterMenuOpen,
    canUseReaderPageActions,
    canOpenNextEpisode,
    canOpenPreviousEpisode,
    canUseNextPageButton,
    canUsePreviousPageButton,
    closeReaderPanel,
    episode,
    handleCreateBookmark,
    handleEpisodeMove,
    handleOpenStoryGuide,
    handlePageMove,
    handleReturnToLibrary,
    handleToggleReaderFullscreen,
    isBookmarkSaving,
    isStoryGuideOpen,
    isEpisodeLoading,
    isReaderAiAssistantAvailable,
    isReaderAiAssistantOpen,
    isReaderIllustrationOpen,
    isReaderMemoOpen,
    isReaderAiAssistantUnavailableMessage,
    isReaderBookmarksOpen,
    isReaderExperimentalFontOpen,
    isReaderFullscreen,
    isReaderModalOpen,
    isReaderSettingsOpen,
    isReaderSpeechOpen,
    isReaderSpeechPaused,
    isReaderSpeechPlaying,
    isReaderJumpHistoryOpen,
    isReaderTocOpen,
    isTouchDevice,
    readerForwardPageDirection,
    readingMode,
    readerControlViewportWidth,
    readerPageIndicatorWidth,
    setIsReaderOverflowOpen,
    toggleReaderPanel
  });

  return {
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
  };
}
