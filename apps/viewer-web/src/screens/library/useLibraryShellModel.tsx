import type { Dispatch, SetStateAction } from "react";
import type { useNovelPublications } from "../../hooks/useNovelPublications";
import { formatDate } from "../../shared/date";
import type { LibraryScreenShellProps, LibraryShellProps } from "../LibraryShell";
import type { useFetcherLibraryModel } from "./useFetcherLibraryModel";

type LibraryPanelProps = LibraryScreenShellProps["libraryPanelProps"];
type TocPanelProps = NonNullable<LibraryScreenShellProps["tocPanelProps"]>;
type MobileLibraryPanel = LibraryScreenShellProps["activeMobileLibraryPanel"];
type FetcherLibraryModel = ReturnType<typeof useFetcherLibraryModel>;
type NovelPublicationsModel = ReturnType<typeof useNovelPublications>;

type UseLibraryShellModelInput = {
  activeMobileLibraryPanel: MobileLibraryPanel;
  aiGeneration: LibraryShellProps["aiGeneration"];
  clientUpdateRequired: LibraryShellProps["status"]["clientUpdateRequired"];
  currentNovel: TocPanelProps["currentNovel"];
  error: LibraryShellProps["status"]["error"];
  episodeDisplayLookup: TocPanelProps["episodeDisplayLookup"];
  fetcher: FetcherLibraryModel;
  filteredNovelsCount: number;
  googleBooksConfigNotice: string | null;
  isInitialLoading: boolean;
  isMobileLibraryViewport: boolean;
  isNovelLoading: boolean;
  isShowingAllBookmarks: boolean;
  libraryControls: LibraryPanelProps["libraryControls"];
  libraryFilterQuery: LibraryPanelProps["libraryFilterQuery"];
  libraryNotice: LibraryPanelProps["libraryNotice"];
  libraryPagination: LibraryPanelProps["libraryPagination"];
  novelPublications: NovelPublicationsModel;
  novelsCount: number;
  onBackToLibrary: () => void;
  onClearLibraryFilter: LibraryPanelProps["onClearLibraryFilter"];
  onDeleteBookmark: TocPanelProps["onDeleteBookmark"];
  onLibraryFilterQueryChange: LibraryPanelProps["onLibraryFilterQueryChange"];
  onLibraryPageChange: LibraryPanelProps["onLibraryPageChange"];
  onOpenBookmark: TocPanelProps["onOpenBookmark"];
  onOpenEpisode: TocPanelProps["onOpenEpisode"];
  onOpenLastRead: TocPanelProps["onOpenLastRead"];
  onOpenNovelToc: (novelId: string) => void;
  onSelectNovel: LibraryPanelProps["onSelectNovel"];
  readerBookmarks: Pick<TocPanelProps, "bookmarks" | "latestBookmark" | "pendingBookmarkId" | "visibleBookmarks">;
  readerToc: Pick<TocPanelProps, "preferFriendlyEpisodeLabels" | "toc" | "tocPagination" | "visibleTocEpisodes">;
  runtimeStatus: LibraryShellProps["status"]["runtimeStatus"];
  runtimeStatusLabel: string;
  setIsShowingAllBookmarks: Dispatch<SetStateAction<boolean>>;
  setTocPage: TocPanelProps["onTocPageChange"];
  selectedNovelId: string | null;
  viewerBuildCommitDate: string;
  viewerBuildSummary: string;
  visibleLibraryNovels: LibraryPanelProps["visibleLibraryNovels"];
};

export function useLibraryShellModel({
  activeMobileLibraryPanel,
  aiGeneration,
  clientUpdateRequired,
  currentNovel,
  error,
  episodeDisplayLookup,
  fetcher,
  filteredNovelsCount,
  googleBooksConfigNotice,
  isInitialLoading,
  isMobileLibraryViewport,
  isNovelLoading,
  isShowingAllBookmarks,
  libraryControls,
  libraryFilterQuery,
  libraryNotice,
  libraryPagination,
  novelPublications,
  novelsCount,
  onBackToLibrary,
  onClearLibraryFilter,
  onDeleteBookmark,
  onLibraryFilterQueryChange,
  onLibraryPageChange,
  onOpenBookmark,
  onOpenEpisode,
  onOpenLastRead,
  onOpenNovelToc,
  onSelectNovel,
  readerBookmarks,
  readerToc,
  runtimeStatus,
  runtimeStatusLabel,
  selectedNovelId,
  setIsShowingAllBookmarks,
  setTocPage,
  viewerBuildCommitDate,
  viewerBuildSummary,
  visibleLibraryNovels
}: UseLibraryShellModelInput): LibraryShellProps {
  return {
    aiGeneration,
    onBackToLibrary,
    isMobileLibraryViewport,
    libraryScreenProps: {
      activeMobileLibraryPanel,
      isInitialLoading,
      isMobileLibraryViewport,
      libraryPanelProps: {
        activeFetcherTaskEntries: fetcher.activeFetcherTaskEntries,
        activeFetcherTasksCount: fetcher.activeFetcherTasks.length,
        cancelingFetcherTaskIds: fetcher.cancelingFetcherTaskIds,
        controllingFetcherTaskIds: fetcher.controllingFetcherTaskIds,
        downloadForce: fetcher.downloadForce,
        downloadTarget: fetcher.downloadTarget,
        filteredNovelsCount,
        isDownloadDropActive: fetcher.isDownloadDropActive,
        isDownloadSubmitting: fetcher.isDownloadSubmitting,
        isLibraryExporting: fetcher.isLibraryExporting,
        isLibraryImporting: fetcher.isLibraryImporting,
        libraryControls,
        libraryFilterQuery,
        libraryNotice,
        libraryPagination,
        fetcherQueueRunning: fetcher.fetcherQueue?.running ?? false,
        fetcherStatusCheckedAt: fetcher.fetcherStatusCheckedAt,
        fetcherStatusError: fetcher.fetcherStatusError,
        fetcherTaskEntries: fetcher.fetcherTaskEntries,
        novelsCount,
        onClearLibraryFilter,
        onCoversUpdated: novelPublications.reloadCovers,
        onEpubImported: fetcher.handleEpubImported,
        onDownloadDragEnter: (event) => {
          event.preventDefault();
          fetcher.setIsDownloadDropActive(true);
        },
        onDownloadDragLeave: (event) => {
          event.preventDefault();
          if (event.currentTarget === event.target) {
            fetcher.setIsDownloadDropActive(false);
          }
        },
        onDownloadDragOver: (event) => {
          event.preventDefault();
          fetcher.setIsDownloadDropActive(true);
        },
        onDownloadDrop: fetcher.handleDownloadDrop,
        onDownloadForceChange: fetcher.setDownloadForce,
        onDownloadSubmit: fetcher.handleDownloadSubmit,
        onDownloadTargetChange: fetcher.setDownloadTarget,
        onExportLibrary: fetcher.handleExportLibrary,
        onImportLibrary: fetcher.handleImportLibrary,
        onCancelFetcherTask: fetcher.handleCancelFetcherTask,
        onPauseFetcherTask: fetcher.handlePauseFetcherTask,
        onResumeFetcherTask: fetcher.handleResumeFetcherTask,
        onLibraryFilterQueryChange,
        onLibraryPageChange,
        onOpenLastRead,
        onOpenNovelToc: isMobileLibraryViewport ? onOpenNovelToc : undefined,
        onResumeNovel: fetcher.handleResumeNovel,
        onSelectNovel,
        queueStatusLabel: fetcher.queueStatusLabel,
        resumingNovelIds: fetcher.fetcherActionBusyNovelIds,
        resumableNovels: fetcher.resumableNovels,
        selectedNovelId,
        onUpdateNovels: fetcher.handleUpdateNovels,
        updatableNovels: fetcher.updatableNovels,
        updatingNovelIds: fetcher.fetcherActionBusyNovelIds,
        visibleLibraryNovels
      },
      tocPanelProps:
        !selectedNovelId || (isMobileLibraryViewport && activeMobileLibraryPanel !== "details")
          ? null
          : {
              bookmarks: readerBookmarks.bookmarks,
              currentNovel,
              episodeDisplayLookup,
              isMobileLibraryViewport,
              isNovelActionSubmitting:
                fetcher.isNovelActionSubmitting || (currentNovel ? fetcher.fetcherActionBusyNovelIds.has(currentNovel.novelId) : false),
              isNovelLoading,
              publicationProps: {
                displayCoverEntryId: novelPublications.displayCoverEntryId,
                entries: novelPublications.entries,
                isLoading: novelPublications.isLoading,
                onClear: (entry) => novelPublications.saveEntry(entry.id, { kind: entry.kind, mode: "none" }),
                onCreateISBN: (kind, isbn13) => novelPublications.createEntry({ kind, mode: "isbn", isbn13 }),
                onDisable: (entry) => novelPublications.saveEntry(entry.id, { kind: entry.kind, mode: "disabled" }),
                onRedisplay: (entry) => novelPublications.saveEntry(entry.id, { kind: entry.kind, mode: "visible" }),
                onSaveISBN: (entryId, isbn13) => {
                  const entry = novelPublications.entries.find((candidate) => candidate.id === entryId);
                  return novelPublications.saveEntry(entryId, { kind: entry?.kind, mode: "isbn", isbn13 });
                },
                onSaveCover: novelPublications.saveCover,
                onSaveDisplayTitle: novelPublications.saveDisplayTitle,
                onSetDisplayCover: (entryId) => novelPublications.setDisplayCover({ entryId }),
                savingEntryId: novelPublications.savingEntryId
              },
              isResumeSubmitting: currentNovel ? fetcher.fetcherActionBusyNovelIds.has(currentNovel.novelId) : false,
              isShowingAllBookmarks,
              latestBookmark: readerBookmarks.latestBookmark,
              novelsCount,
              onBackToLibrary,
              onDeleteBookmark,
              onOpenBookmark,
              onOpenEpisode,
              onOpenLastRead,
              onRemoveNovel: fetcher.handleRemoveCurrentNovel,
              onResumeNovel: fetcher.handleResumeNovel,
              onTocPageChange: setTocPage,
              onToggleShowingAllBookmarks: () => setIsShowingAllBookmarks((current) => !current),
              onUpdateNovel: fetcher.handleUpdateCurrentNovel,
              pendingBookmarkId: readerBookmarks.pendingBookmarkId,
              preferFriendlyEpisodeLabels: readerToc.preferFriendlyEpisodeLabels,
              onVolumesChanged: fetcher.handleVolumesChanged,
              toc: readerToc.toc?.novelId === selectedNovelId ? readerToc.toc : null,
              tocPagination: readerToc.tocPagination,
              visibleBookmarks: readerBookmarks.visibleBookmarks,
              visibleTocEpisodes: readerToc.visibleTocEpisodes
            }
    },
    queue: {
      runningFetcherTasks: fetcher.runningFetcherTasks,
      fetcherQueue: fetcher.fetcherQueue,
      fetcherStatusCheckedAt: fetcher.fetcherStatusCheckedAt,
      fetcherStatusError: fetcher.fetcherStatusError,
      fetcherTasksFailedCount: fetcher.fetcherTasks?.failedCount ?? 0,
      fetcherTasksPausedCount: fetcher.fetcherTasks?.pausedCount ?? 0,
      fetcherTasksInterruptedCount: fetcher.fetcherTasks?.interruptedCount ?? 0,
      fetcherUpdateNotice: fetcher.fetcherUpdateNotice,
      hasFetcherStatus: fetcher.hasFetcherStatus,
      queuedTaskPreviewEntries: fetcher.queuedTaskPreviewEntries,
      queueStatusLabel: fetcher.queueStatusLabel,
      pausedFetcherTaskPreviewEntries: fetcher.pausedFetcherTaskPreviewEntries,
      interruptedFetcherTaskPreviewEntries: fetcher.interruptedFetcherTaskPreviewEntries,
      recentFailedFetcherTaskPreviewEntries: fetcher.recentFailedFetcherTaskPreviewEntries,
    },
    status: {
      clientUpdateRequired,
      error,
      formatDate,
      googleBooksConfigNotice,
      runtimeStatus,
      runtimeStatusLabel,
      viewerBuildCommitDate,
      viewerBuildSummary
    }
  };
}
