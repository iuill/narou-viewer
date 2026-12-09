import { useCallback, useEffect, useRef, useState, type RefObject, type SetStateAction } from "react";
import type { StoryGuideTab } from "../ReaderExtractionTabs";
import type { ScreenMode } from "./useReaderState";

export type ReaderPanelView =
  | "center-menu"
  | "toc"
  | "jump-history"
  | "bookmarks"
  | "speech"
  | "settings"
  | "experimental-font"
  | "story-guide"
  | "selection"
  | "reader-ai"
  | "memo"
  | "illustration";

type UseReaderPanelsParams = {
  closeImageViewer: () => void;
  isImageViewerOpen: boolean;
  readerControlsRef: RefObject<HTMLDivElement | null>;
  readerOverflowRef: RefObject<HTMLDivElement | null>;
  readerPanelRef: RefObject<HTMLElement | null>;
  screenMode: ScreenMode;
  selectedNovelId: string | null;
};

type ReaderPanelState = {
  activeReaderPanel: ReaderPanelView | null;
  animateReaderMenuEntrance: boolean;
  guideTab: StoryGuideTab;
  guideNovelId: string | null;
};

const initialPanelState: ReaderPanelState = {
  activeReaderPanel: null,
  animateReaderMenuEntrance: false,
  guideTab: "characters",
  guideNovelId: null
};

export function useReaderPanels({
  closeImageViewer,
  isImageViewerOpen,
  readerControlsRef,
  readerOverflowRef,
  readerPanelRef,
  screenMode,
  selectedNovelId
}: UseReaderPanelsParams) {
  const [{ activeReaderPanel, animateReaderMenuEntrance, guideTab, guideNovelId }, setPanelState] = useState(initialPanelState);
  const [isReaderOverflowOpen, setIsReaderOverflowOpen] = useState(false);

  const worldMapDirty = useRef(false);

  const setWorldMapDirty = useCallback((dirty: boolean) => {
    worldMapDirty.current = dirty;
  }, []);

  const mayLeaveMap = useCallback(() => {
    if (!worldMapDirty.current) return true;
    if (!window.confirm("保存していないプロンプトの変更を破棄しますか？")) return false;
    worldMapDirty.current = false;
    return true;
  }, []);

  const setActiveReaderPanel = useCallback((next: SetStateAction<ReaderPanelView | null>, tab?: StoryGuideTab) => {
    if (tab !== "world-map" && !mayLeaveMap()) return false;

    setPanelState((current) => {
      const previous = current.activeReaderPanel;
      const view = typeof next === "function" ? next(previous) : next;
      const nextTab = tab ?? current.guideTab;
      const nextGuideNovelId = tab === undefined ? current.guideNovelId : selectedNovelId;
      return view === previous && nextTab === current.guideTab && nextGuideNovelId === current.guideNovelId ? current : {
        activeReaderPanel: view,
        animateReaderMenuEntrance: view === "center-menu" && (previous === null || previous === "selection"),
        guideTab: nextTab,
        guideNovelId: nextGuideNovelId
      };
    });
    return true;
  }, [mayLeaveMap, selectedNovelId]);

  const closeReaderPanel = useCallback(() => {
    if (!setActiveReaderPanel(null)) return false;
    setIsReaderOverflowOpen(false);
    return true;
  }, [setActiveReaderPanel]);

  const showReaderMenu = useCallback(() => {
    if (setActiveReaderPanel("center-menu")) setIsReaderOverflowOpen(false);
  }, [setActiveReaderPanel]);

  const closeActiveReaderPanel = useCallback(() => setActiveReaderPanel(null), [setActiveReaderPanel]);

  const closeExtractionPanel = useCallback(() => {
    // Extraction refreshes can close their own view, but should never dismiss a map draft.
    setPanelState((current) => current.activeReaderPanel === "story-guide" && current.guideTab !== "world-map"
      ? initialPanelState
      : current);
  }, []);

  const openGuideTab = useCallback((tab: StoryGuideTab) => {
    if (!setActiveReaderPanel("story-guide", tab)) return false;
    setIsReaderOverflowOpen(false);
    return true;
  }, [setActiveReaderPanel]);

  const openCharacterSummaryPanel = useCallback(() => openGuideTab("characters"), [openGuideTab]);
  const openTermsPanel = useCallback(() => openGuideTab("terms"), [openGuideTab]);
  const openWorldMap = useCallback(() => openGuideTab("world-map"), [openGuideTab]);

  const openReaderSelectionPanel = useCallback(() => {
    setIsReaderOverflowOpen(false);
    setActiveReaderPanel("selection");
  }, [setActiveReaderPanel]);

  const openReaderAiAssistantPanel = useCallback(() => {
    setIsReaderOverflowOpen(false);
    setActiveReaderPanel("reader-ai");
  }, [setActiveReaderPanel]);

  const toggleReaderPanel = useCallback((panel: Exclude<ReaderPanelView, "story-guide">) => {
    setIsReaderOverflowOpen(false);
    setActiveReaderPanel((current) => (current === panel ? null : panel));
  }, [setActiveReaderPanel]);

  useEffect(() => {
    if (!isReaderOverflowOpen) {
      return;
    }

    function handlePointerDown(event: PointerEvent) {
      const target = event.target as Node;
      if (readerOverflowRef.current?.contains(target)) {
        return;
      }

      setIsReaderOverflowOpen(false);
    }

    document.addEventListener("pointerdown", handlePointerDown);
    return () => {
      document.removeEventListener("pointerdown", handlePointerDown);
    };
  }, [isReaderOverflowOpen, readerOverflowRef]);

  useEffect(() => {
    if (screenMode !== "reader" || activeReaderPanel === null) {
      return;
    }

    function handlePointerDown(event: PointerEvent) {
      const target = event.target as Node;
      const isInsidePanel = readerPanelRef.current?.contains(target) ?? false;
      const isInsideControls = readerControlsRef.current?.contains(target) ?? false;
      const targetElement = target.nodeType === 1 ? (target as Element) : null;
      const isInsideReaderInteractive = (targetElement?.closest("[data-reader-panel-interactive]") ?? null) !== null;

      if (!isImageViewerOpen && !isInsidePanel && !isInsideControls && !isInsideReaderInteractive) {
        setActiveReaderPanel(null);
      }
    }

    function handleKeyDown(event: KeyboardEvent) {
      if (!isImageViewerOpen && event.key === "Escape" && activeReaderPanel !== "memo" && activeReaderPanel !== "illustration") {
        if (!setActiveReaderPanel(null)) return;
        if (activeReaderPanel !== "selection") {
          readerControlsRef.current?.querySelector<HTMLButtonElement>(".reader-center-menu-button")?.focus({ preventScroll: true });
        }
      }
    }

    document.addEventListener("pointerdown", handlePointerDown);
    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("pointerdown", handlePointerDown);
      document.removeEventListener("keydown", handleKeyDown);
    };
  }, [activeReaderPanel, isImageViewerOpen, readerControlsRef, readerPanelRef, screenMode, setActiveReaderPanel]);

  useEffect(() => {
    if (screenMode === "reader") {
      return;
    }

    setPanelState(initialPanelState);
    setIsReaderOverflowOpen(false);
    closeImageViewer();
  }, [closeImageViewer, screenMode]);

  return {
    activeReaderPanel,
    animateReaderMenuEntrance,
    closeActiveReaderPanel,
    closeExtractionPanel,
    closeReaderPanel,
    storyGuideTab: activeReaderPanel === "story-guide" ? guideTab : null,
    lastStoryGuideTab: guideNovelId === selectedNovelId ? guideTab : "characters",
    setWorldMapDirty,
    openWorldMap,
    isReaderAiAssistantOpen: activeReaderPanel === "reader-ai",
    isReaderSelectionOpen: activeReaderPanel === "selection",
    isReaderIllustrationOpen: activeReaderPanel === "illustration",
    isReaderMemoOpen: activeReaderPanel === "memo",
    isReaderBookmarksOpen: activeReaderPanel === "bookmarks",
    isReaderExperimentalFontOpen: activeReaderPanel === "experimental-font",
    isReaderOverflowOpen,
    isReaderSettingsOpen: activeReaderPanel === "settings",
    isReaderSpeechOpen: activeReaderPanel === "speech",
    isReaderJumpHistoryOpen: activeReaderPanel === "jump-history",
    isReaderTocOpen: activeReaderPanel === "toc",
    openCharacterSummaryPanel,
    openReaderAiAssistantPanel,
    openReaderSelectionPanel,
    openTermsPanel,
    setIsReaderOverflowOpen,
    showReaderMenu,
    toggleReaderPanel
  };
}
