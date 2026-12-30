import { useCallback, useEffect, useEffectEvent, useMemo, useRef, useState, type Dispatch, type SetStateAction } from "react";
import { fetchInitialData, fetchLibraryNovels } from "../features/library/api";
import type { NovelSummary } from "../features/library/types";
import type { RuntimeStatusResponse } from "../features/runtime/types";
import { paginateItems, type PaginationResult } from "../features/library/pagination";
import { defaultLibraryOptions, libraryFilterChoices, selectLibraryNovels, type LibraryOptions } from "../features/library/search";

const LIBRARY_PAGE_SIZE = 12;

type InitialLibraryData = {
  runtimeStatus: RuntimeStatusResponse;
  novels: NovelSummary[];
};

type UseLibraryOptions = {
  initialNovelId: string | null;
  isMobileLibraryViewport: boolean;
  onRuntimeStatusLoaded: (status: RuntimeStatusResponse) => void;
  onError: (message: string | null) => void;
  fetchData?: () => Promise<InitialLibraryData>;
};

type UseLibraryResult = {
  novels: NovelSummary[];
  setNovels: Dispatch<SetStateAction<NovelSummary[]>>;
  filteredNovels: NovelSummary[];
  visibleLibraryNovels: NovelSummary[];
  libraryPagination: PaginationResult<NovelSummary>;
  libraryFilterQuery: string;
  libraryOptions: LibraryOptions;
  changeLibraryOptions: (value: LibraryOptions) => void;
  librarySites: string[];
  libraryAuthors: string[];
  setLibraryFilterQuery: Dispatch<SetStateAction<string>>;
  clearLibraryFilter: () => void;
  changeLibraryFilterQuery: (query: string) => void;
  libraryPage: number;
  setLibraryPage: Dispatch<SetStateAction<number>>;
  libraryReloadKey: number;
  requestLibraryReload: () => void;
  selectedNovelId: string | null;
  setSelectedNovelId: Dispatch<SetStateAction<string | null>>;
  currentNovel: NovelSummary | null;
  isInitialLoading: boolean;
};

function toErrorMessage(error: unknown): string {
  return error instanceof Error ? error.message : "Unknown error";
}

export function useLibrary({
  initialNovelId,
  isMobileLibraryViewport,
  onRuntimeStatusLoaded,
  onError,
  fetchData = fetchInitialData
}: UseLibraryOptions): UseLibraryResult {
  const [novels, setNovels] = useState<NovelSummary[]>([]);
  const [libraryFilterQuery, setLibraryFilterQuery] = useState("");
  const [libraryOptions, setLibraryOptions] = useState(defaultLibraryOptions);
  const [libraryPage, setLibraryPage] = useState(1);
  const [libraryReloadKey, setLibraryReloadKey] = useState(0);
  const [selectedNovelId, setSelectedNovelId] = useState<string | null>(initialNovelId);
  const [isInitialLoading, setIsInitialLoading] = useState(true);

  const requestLibraryReload = useCallback(() => setLibraryReloadKey((current) => current + 1), []);
  const clearLibraryFilter = useCallback(() => {
    setLibraryFilterQuery("");
    setLibraryOptions((current) => ({ ...defaultLibraryOptions, sort: current.sort }));
    setLibraryPage(1);
  }, []);
  const changeLibraryFilterQuery = useCallback((query: string) => {
    setLibraryFilterQuery(query);
    setLibraryPage(1);
  }, []);
  const changeLibraryOptions = useCallback((value: LibraryOptions) => {
    setLibraryOptions(value);
    setLibraryPage(1);
  }, []);
  const { librarySites, libraryAuthors } = useMemo(() => libraryFilterChoices(novels), [novels]);
  const filteredNovels = useMemo(
    () => selectLibraryNovels(novels, libraryFilterQuery, libraryOptions),
    [novels, libraryFilterQuery, libraryOptions]
  );
  const libraryPagination = useMemo(
    () => paginateItems(filteredNovels, libraryPage, LIBRARY_PAGE_SIZE),
    [filteredNovels, libraryPage]
  );
  const currentNovel = useMemo(
    () => novels.find((novel) => novel.novelId === selectedNovelId) ?? null,
    [novels, selectedNovelId]
  );

  // biome-ignore lint/correctness/useExhaustiveDependencies: libraryReloadKey intentionally reloads library data.
  useEffect(() => {
    let cancelled = false;

    async function loadInitialData() {
      onError(null);

      try {
        const { runtimeStatus, novels: nextNovels } = await fetchData();

        if (cancelled) {
          return;
        }

        onRuntimeStatusLoaded(runtimeStatus);
        setNovels(nextNovels);
        setSelectedNovelId((current) => current && nextNovels.some((novel) => novel.novelId === current) ? current : null);
      } catch (loadError) {
        if (!cancelled) {
          onError(toErrorMessage(loadError));
        }
      } finally {
        if (!cancelled) {
          setIsInitialLoading(false);
        }
      }
    }

    void loadInitialData();

    return () => {
      cancelled = true;
    };
  }, [fetchData, libraryReloadKey, onError, onRuntimeStatusLoaded]);

  useEffect(() => {
    if (libraryPage !== libraryPagination.currentPage) {
      setLibraryPage(libraryPagination.currentPage);
    }
  }, [libraryPage, libraryPagination.currentPage]);

  const selectedNovelIndex = filteredNovels.findIndex((novel) => novel.novelId === selectedNovelId);
  const previousSelection = useRef({ selectedNovelId, libraryFilterQuery, libraryOptions });

  useEffect(() => {
    const previous = previousSelection.current;
    previousSelection.current = { selectedNovelId, libraryFilterQuery, libraryOptions };
    if (selectedNovelIndex < 0) {
      return;
    }

    // 1ペインでは本文から戻っても選択が残る。条件変更時は一覧の先頭を優先する。
    const filtersChanged = previous.libraryFilterQuery !== libraryFilterQuery || previous.libraryOptions !== libraryOptions;
    if (isMobileLibraryViewport && previous.selectedNovelId === selectedNovelId && filtersChanged) {
      return;
    }

    const nextPage = Math.floor(selectedNovelIndex / LIBRARY_PAGE_SIZE) + 1;
    setLibraryPage((currentPage) => (currentPage === nextPage ? currentPage : nextPage));
  }, [isMobileLibraryViewport, libraryFilterQuery, libraryOptions, selectedNovelId, selectedNovelIndex]);

  return {
    novels,
    setNovels,
    filteredNovels,
    visibleLibraryNovels: libraryPagination.items,
    libraryPagination,
    libraryFilterQuery,
    libraryOptions,
    changeLibraryOptions,
    librarySites,
    libraryAuthors,
    setLibraryFilterQuery,
    clearLibraryFilter,
    changeLibraryFilterQuery,
    libraryPage,
    setLibraryPage,
    libraryReloadKey,
    requestLibraryReload,
    selectedNovelId,
    setSelectedNovelId,
    currentNovel,
    isInitialLoading
  };
}

export function useLibraryReadingRefresh(
  enabled: boolean,
  novels: NovelSummary[],
  setNovels: Dispatch<SetStateAction<NovelSummary[]>>
): void {
  const refresh = useEffectEvent(async (signal: AbortSignal) => {
    const requestedNovels = new Map(novels.map((novel) => [novel.novelId, novel]));
    const latestNovels = await fetchLibraryNovels(signal);
    if (signal.aborted) {
      return;
    }
    const latestById = new Map(latestNovels.map((novel) => [novel.novelId, novel]));
    setNovels((current) => {
      if (signal.aborted) {
        return current;
      }
      let changed = false;
      const next = current.map((novel) => {
        const latest = latestById.get(novel.novelId);
        if (
          !latest ||
          requestedNovels.get(novel.novelId) !== novel ||
          (novel.lastReadEpisodeIndex === latest.lastReadEpisodeIndex &&
            novel.lastReadAt === latest.lastReadAt &&
            novel.lastReadEpisodeTitle === latest.lastReadEpisodeTitle)
        ) {
          return novel;
        }
        changed = true;
        return {
          ...novel,
          lastReadEpisodeIndex: latest.lastReadEpisodeIndex,
          lastReadAt: latest.lastReadAt,
          lastReadEpisodeTitle: latest.lastReadEpisodeTitle
        };
      });
      return changed ? next : current;
    });
  });

  useEffect(() => {
    if (!enabled) {
      return;
    }
    let pending: AbortController | null = null;

    function cancelRefresh() {
      pending?.abort();
      pending = null;
    }

    async function refreshOnResume() {
      if (document.hidden || pending) {
        return;
      }
      const request = new AbortController();
      pending = request;
      try {
        await refresh(request.signal);
      } catch {
        // A background refresh can be retried the next time the window resumes.
      } finally {
        if (pending === request) {
          pending = null;
        }
      }
    }

    function handleVisibilityChange() {
      if (document.hidden) {
        cancelRefresh();
      } else {
        void refreshOnResume();
      }
    }

    document.addEventListener("visibilitychange", handleVisibilityChange);
    window.addEventListener("focus", refreshOnResume);
    return () => {
      cancelRefresh();
      document.removeEventListener("visibilitychange", handleVisibilityChange);
      window.removeEventListener("focus", refreshOnResume);
    };
  }, [enabled]);
}
