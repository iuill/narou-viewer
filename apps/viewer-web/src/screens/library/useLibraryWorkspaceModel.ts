import type { useAiSettings } from "../../features/ai-generation/useAiSettings";
import { useMemo, useState } from "react";
import {
  formatViewerBuildCommitDate,
  formatViewerBuildSummary,
  viewerBuildInfo
} from "../../buildInfo";
import type { ApiClientUpdateRequiredEventDetail } from "../../api/contract";
import type { NovelSummary } from "../../features/library/types";
import { useAutoClearedNotice } from "../../hooks/useAutoClearedNotice";
import { useNovelPublications } from "../../hooks/useNovelPublications";
import { findRuntimeService } from "../../hooks/useRuntimeStatus";
import type { RuntimeStatusResponse, RuntimeStatusService } from "../../features/runtime/types";
import type { ReaderRouteControllerProps } from "../../routes/ReaderRouteController";
import { formatDate } from "../../shared/date";
import { useAiGenerationWorkspaceModel } from "../ai-generation/useAiGenerationWorkspaceModel";
import type { LibraryShellProps } from "../LibraryShell";
import type { ReaderWorkspaceModel } from "../reader/useReaderWorkspaceModel";
import { useFetcherLibraryModel } from "./useFetcherLibraryModel";
import { useLibraryShellModel } from "./useLibraryShellModel";

type MobileLibraryPanel = "library" | "details";

type UseLibraryWorkspaceModelInput = {
  aiGenerationRuntimeService: RuntimeStatusService | null;
  clientUpdateRequired: ApiClientUpdateRequiredEventDetail | null;
  currentNovel: NovelSummary | null;
  error: string | null;
  fetcherRuntimeService: RuntimeStatusService | null;
  filteredNovels: NovelSummary[];
  initialNovelId: string | null;
  isInitialLoading: boolean;
  isMobileLibraryViewport: boolean;
  libraryControls: LibraryShellProps["libraryScreenProps"]["libraryPanelProps"]["libraryControls"];
  libraryFilterQuery: string;
  libraryPagination: LibraryShellProps["libraryScreenProps"]["libraryPanelProps"]["libraryPagination"];
  libraryReloadKey: number;
  novels: NovelSummary[];
  onClearLibraryFilter: () => void;
  onLibraryFilterQueryChange: (value: string) => void;
  onLibraryPageChange: (page: number) => void;
  readerWorkspace: ReaderWorkspaceModel;
  aiSettings: ReturnType<typeof useAiSettings>;
  requestLibraryReload: () => void;
  runtimeStatus: RuntimeStatusResponse | null;
  runtimeStatusLabel: string;
  selectedNovelId: string | null;
  setError: (message: string | null) => void;
  visibleLibraryNovels: NovelSummary[];
};

export type LibraryWorkspaceModel = {
  routeController: ReaderRouteControllerProps;
  shell: LibraryShellProps;
};

export function useLibraryWorkspaceModel({
  aiGenerationRuntimeService,
  clientUpdateRequired,
  currentNovel,
  error,
  fetcherRuntimeService,
  filteredNovels,
  initialNovelId,
  isInitialLoading,
  isMobileLibraryViewport,
  libraryControls,
  libraryFilterQuery,
  libraryPagination,
  libraryReloadKey,
  novels,
  onClearLibraryFilter,
  onLibraryFilterQueryChange,
  onLibraryPageChange,
  readerWorkspace,
  aiSettings,
  requestLibraryReload,
  runtimeStatus,
  runtimeStatusLabel,
  selectedNovelId,
  setError,
  visibleLibraryNovels
}: UseLibraryWorkspaceModelInput): LibraryWorkspaceModel {
  const [libraryNotice, setLibraryNotice] = useAutoClearedNotice(5000);
  const [mobileLibraryPanel, setMobileLibraryPanel] = useState<MobileLibraryPanel>(() =>
    initialNovelId ? "details" : "library"
  );

  const fetcher = useFetcherLibraryModel({
    currentNovel,
    fetcherRuntimeService,
    libraryReloadKey,
    novels,
    onError: setError,
    readerCommands: readerWorkspace.commands.readerCommands,
    readerSessionCommands: readerWorkspace.commands.readerSessionCommands,
    requestLibraryReload,
    screenMode: readerWorkspace.screenMode,
    setLibraryNotice
  });
  const aiGeneration = useAiGenerationWorkspaceModel({
    isPaused: readerWorkspace.screenMode === "reader",
    libraryReloadKey,
    novels,
    onOpenNovelFromJob: (novelId) => {
      // PC の作品詳細は一覧の選択と連動する。モバイルは本文を直接開くため絞り込みを保つ。
      if (!isMobileLibraryViewport && !filteredNovels.some((novel) => novel.novelId === novelId)) {
        onClearLibraryFilter();
      }
      handleSelectNovel(novelId);
      setMobileLibraryPanel("library");
    },
    settings: aiSettings,
    runtimeService: aiGenerationRuntimeService,
    selectedNovelId
  });
  const novelPublications = useNovelPublications({
    novelId: selectedNovelId,
    onError: setError,
    onSaved: requestLibraryReload
  });
  const googleBooksRuntimeService = useMemo(() => findRuntimeService(runtimeStatus, "google-books"), [runtimeStatus]);
  const googleBooksConfigNotice =
    googleBooksRuntimeService?.status === "warn" ? googleBooksRuntimeService.detail : null;
  const viewerBuildSummary = formatViewerBuildSummary(viewerBuildInfo);
  const viewerBuildCommitDate = formatViewerBuildCommitDate(viewerBuildInfo, formatDate);
  const activeMobileLibraryPanel: MobileLibraryPanel =
    selectedNovelId && mobileLibraryPanel === "details" ? "details" : "library";

  function handleSelectNovel(novelId: string) {
    readerWorkspace.commands.readerCommands.selectNovel(novelId, { openInReader: isMobileLibraryViewport });
    if (isMobileLibraryViewport) {
      setMobileLibraryPanel("library");
    }
  }

  function handleOpenNovelToc(novelId: string) {
    readerWorkspace.commands.readerCommands.selectNovel(novelId, { openInReader: false });
    setMobileLibraryPanel("details");
  }

  function closeDetails() {
    if (!isMobileLibraryViewport) {
      readerWorkspace.commands.readerCommands.clearSelection({ clearNovel: true });
    }
    setMobileLibraryPanel("library");
  }

  const routeController: ReaderRouteControllerProps = {
    // Reading a book can remove it from the unread filter. Keep the reader open until the user returns.
    filteredNovels: readerWorkspace.screenMode === "reader" ? novels : filteredNovels,
    isInitialLoading,
    isMobileLibraryViewport,
    onClearSelection: () => readerWorkspace.commands.readerCommands.clearSelection({ clearNovel: true }),
    onShowMobileLibraryPanel: () => setMobileLibraryPanel("library"),
    selectedNovelId
  };

  const shell = useLibraryShellModel({
    activeMobileLibraryPanel,
    aiGeneration,
    clientUpdateRequired,
    currentNovel,
    error,
    episodeDisplayLookup: readerWorkspace.metadata.episodeDisplayLookup,
    fetcher,
    filteredNovelsCount: filteredNovels.length,
    googleBooksConfigNotice,
    isInitialLoading,
    isMobileLibraryViewport,
    isNovelLoading: readerWorkspace.metadata.isNovelLoading,
    isShowingAllBookmarks: readerWorkspace.metadata.isShowingAllBookmarks,
    libraryControls,
    libraryFilterQuery,
    libraryNotice,
    libraryPagination,
    novelPublications,
    novelsCount: novels.length,
    onBackToLibrary: closeDetails,
    onClearLibraryFilter,
    onDeleteBookmark: readerWorkspace.commands.handleDeleteBookmark,
    onLibraryFilterQueryChange,
    onLibraryPageChange: (page) => {
      if (selectedNovelId && !isMobileLibraryViewport) {
        closeDetails();
      }
      onLibraryPageChange(page);
    },
    onOpenBookmark: readerWorkspace.commands.handleOpenBookmark,
    onOpenEpisode: readerWorkspace.commands.readerCommands.openEpisode,
    onOpenLastRead: (novelId) => readerWorkspace.commands.readerCommands.selectNovel(novelId, { openInReader: true }),
    onOpenNovelToc: handleOpenNovelToc,
    onSelectNovel: handleSelectNovel,
    readerBookmarks: {
      bookmarks: readerWorkspace.selection.bookmarks,
      latestBookmark: readerWorkspace.metadata.latestBookmark,
      pendingBookmarkId: readerWorkspace.metadata.pendingBookmarkId,
      visibleBookmarks: readerWorkspace.metadata.visibleBookmarks
    },
    readerToc: {
      preferFriendlyEpisodeLabels: readerWorkspace.metadata.preferFriendlyEpisodeLabels,
      toc: readerWorkspace.selection.toc,
      tocPagination: readerWorkspace.metadata.tocPagination,
      visibleTocEpisodes: readerWorkspace.metadata.visibleTocEpisodes
    },
    runtimeStatus,
    runtimeStatusLabel,
    selectedNovelId,
    setIsShowingAllBookmarks: readerWorkspace.metadata.setIsShowingAllBookmarks,
    setTocPage: readerWorkspace.metadata.setTocPage,
    viewerBuildCommitDate,
    viewerBuildSummary,
    visibleLibraryNovels
  });

  return {
    routeController,
    shell
  };
}
