import {
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type Dispatch,
  type SetStateAction,
} from "react";
import { previousVolumeEnd } from "../features/reader/SpoilerBoundaryControl";
import { formatBoundaryLabel } from "../features/reader/episodeLabels";
import { ApiResponseError } from "../api/errors";
import { fetchCharacterSummary } from "../features/characters/api";
import type { CharacterSummaryResponsePage } from "../features/characters/types";
import {
  clearExtraction,
  controlExtractionJob,
  fetchExtractionJobs,
  submitExtraction,
} from "../features/extraction/api";
import type {
  ExtractionGenerationStrategy,
  ExtractionJobsResponse,
} from "../features/extraction/types";
import { fetchTerms } from "../features/terms/api";
import type { TermsResponsePage } from "../features/terms/types";
import type { ExtractionListControls, ExtractionListRequest } from "../features/extraction/listPage";
import type { EpisodeIndex, TocResponse } from "../features/reader/types";
import { compareEpisodeIndex } from "../features/reader/episodeIndex";
import {
  isCharacterSummaryActiveJob,
  isCharacterSummaryCompletedJob,
  isCharacterSummaryRequestAllowed,
  isCharacterSummaryProcessingJob,
  resolveCharacterSummaryRefreshTarget,
} from "../characterSummaryUtils";

type ExtractionTab = "characters" | "terms";
type ListResponse = CharacterSummaryResponsePage | TermsResponsePage;
type ListSnapshot = {
  scope: ExtractionSelectionScope;
  boundary: EpisodeIndex;
  tocOrder: string;
  version: number;
  request: ExtractionListRequest;
  response: ListResponse | null;
  error: string | null;
  legacyMessage?: string;
};

const ACTIVE_EXTRACTION_POLL_INTERVAL_MS = 2000;
const IDLE_EXTRACTION_POLL_INTERVAL_MS = 4000;

type UseExtractionOptions = {
  previousVolume?: boolean;
  currentTocEpisodeIndex: number;
  formatEpisodeOrderLabel: (episodeIndex: string) => string;
  activeTab: ExtractionTab | null;
  includeCurrentEpisode: boolean;
  onIncludeCurrentEpisodeChange: (include: boolean) => void;
  onClosePanel: () => void;
  onOpenPanel: () => boolean;
  onOpenTermsPanel: () => boolean;
  selectedNovelId: string | null;
  setReaderNotice: Dispatch<SetStateAction<string | null>>;
  screenMode: "library" | "reader";
  toc: TocResponse | null;
};

type UseExtractionResult = {
  activeJobs: NonNullable<ExtractionJobsResponse["jobs"]>;
  canGenerate: boolean;
  canClear: boolean;
  completedJobs: NonNullable<ExtractionJobsResponse["jobs"]>;
  controllingJobId: string | null;
  data: CharacterSummaryResponsePage | null;
  termsData: TermsResponsePage | null;
  extractionListControls: Record<ExtractionTab, ExtractionListControls>;
  defaultUpToEpisodeOrder: string | null;
  error: string | null;
  handleClear: () => Promise<void>;
  handleControlJob: (jobId: string, action: "pause" | "resume" | "cancel") => Promise<void>;
  handleGenerate: () => Promise<void>;
  handleOpen: () => void;
  handleOpenTerms: (initialCategory?: "all" | "place") => void;
  isClearing: boolean;
  isLoading: boolean;
  isSubmitting: boolean;
  includeCurrentEpisode: boolean;
  notice: string | null;
  requestedGenerationStrategy: ExtractionGenerationStrategy;
  requestedUpToEpisodeIndex: string;
  setRequestedGenerationStrategy: Dispatch<
    SetStateAction<ExtractionGenerationStrategy>
  >;
  setIncludeCurrentEpisode: (include: boolean) => void;
  setRequestedUpToEpisodeIndex: Dispatch<SetStateAction<string>>;
};

type ExtractionSelectionScope = {
  novelId: string | null;
  token: object;
};

export function useExtraction({
  previousVolume,
  currentTocEpisodeIndex,
  formatEpisodeOrderLabel,
  activeTab,
  includeCurrentEpisode,
  onIncludeCurrentEpisodeChange,
  onClosePanel,
  onOpenPanel,
  onOpenTermsPanel,
  selectedNovelId,
  setReaderNotice,
  screenMode,
  toc,
}: UseExtractionOptions): UseExtractionResult {
  const [requestedUpToEpisodeIndex, setRequestedUpToEpisodeIndex] =
    useState("");
  const [requestedGenerationStrategy, setRequestedGenerationStrategy] =
    useState<ExtractionGenerationStrategy>("parallel_identity");
  const [requests, setRequests] = useState<Partial<Record<ExtractionTab, {
    scope: ExtractionSelectionScope; boundary: EpisodeIndex | null; tocOrder: string; request: ExtractionListRequest;
  }>>>({});
  const [lists, setLists] = useState<Partial<Record<ExtractionTab, ListSnapshot>>>({});
  const [jobs, setJobs] = useState<{ scope: ExtractionSelectionScope; response: ExtractionJobsResponse } | null>(null);
  const [listVersion, setListVersion] = useState(0);
  const [jobsRefresh, setJobsRefresh] = useState(0);
  const [submittedBoundary, setSubmittedBoundary] = useState<{ defaultBoundary: string | null; order: string } | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [isClearing, setIsClearing] = useState(false);
  const [controllingJobId, setControllingJobId] = useState<string | null>(null);
  const [actionError, setError] = useState<string | null>(null);
  const [jobPollError, setJobPollError] = useState<string | null>(null);
  const knownPublicationRef = useRef<{ scope: ExtractionSelectionScope; key: string } | null>(null);
  const open = screenMode === "reader" && activeTab !== null;
  const selectionScope = useMemo<ExtractionSelectionScope>(
    () => ({ novelId: selectedNovelId, token: {} }),
    [selectedNovelId],
  );
  const selectionScopeRef = useRef<ExtractionSelectionScope>(selectionScope);
  useLayoutEffect(() => {
    selectionScopeRef.current = selectionScope;
  }, [selectionScope]);

  const defaultUpToEpisodeOrder = useMemo(() => {
    const end = previousVolume && !includeCurrentEpisode ? previousVolumeEnd(toc?.episodes ?? [], currentTocEpisodeIndex) : -1;
    const episodeOrder = end >= 0 ? end + 1 : currentTocEpisodeIndex + (includeCurrentEpisode ? 1 : 0);
    if (episodeOrder <= 0) {
      return null;
    }

    return String(episodeOrder);
  }, [currentTocEpisodeIndex, includeCurrentEpisode, previousVolume, toc]);
  const requestedUpToEpisodeOrder = useMemo(() => {
    const requested = requestedUpToEpisodeIndex.trim();
    return requested.length > 0 && /^\d+$/.test(requested) ? requested : null;
  }, [requestedUpToEpisodeIndex]);
  const requestedUpToEpisodeActualIndex = useMemo(() => {
    if (!toc || requestedUpToEpisodeOrder === null) {
      return null;
    }

    const requestedOrder = Number.parseInt(requestedUpToEpisodeOrder, 10);
    return toc.episodes[requestedOrder - 1]?.episodeIndex ?? null;
  }, [requestedUpToEpisodeOrder, toc]);
  const displayOrder = resolveCharacterSummaryRefreshTarget({
    defaultUpToEpisodeOrder,
    requestedUpToEpisodeOrder: submittedBoundary?.defaultBoundary === defaultUpToEpisodeOrder
      ? submittedBoundary?.order ?? null
      : null,
  });
  const boundary = displayOrder !== null ? toc?.episodes[Number(displayOrder) - 1]?.episodeIndex ?? null : null;
  // The same boundary ID can move after a TOC edit. Do not reuse a projection
  // against a different order, particularly when a later episode moves earlier.
  const tocOrder = useMemo(
    () => JSON.stringify(toc?.novelId === selectedNovelId ? toc?.episodes.map((episode) => episode.episodeIndex) : []),
    [selectedNovelId, toc],
  );
  const currentBoundary = toc?.novelId === selectedNovelId ? boundary : null;
  const scopedJobs = jobs?.scope === selectionScope ? jobs.response : null;
  const activeJobs = scopedJobs?.jobs.filter((job) => isCharacterSummaryActiveJob(job.status)) ?? [];
  const completedJobs = scopedJobs?.jobs.filter((job) => isCharacterSummaryCompletedJob(job.status)) ?? [];

  function listRequest(tab: ExtractionTab): ExtractionListRequest {
    const entry = requests[tab];
    if (entry?.scope !== selectionScope) {
      return { category: tab === "characters" ? "main" : "all", page: 1 };
    }
    return {
      category: entry.request.category,
      page: entry.boundary === currentBoundary && entry.tocOrder === tocOrder ? entry.request.page : 1
    };
  }

  function changeListRequest(tab: ExtractionTab, request: ExtractionListRequest) {
    setRequests((current) => ({
      ...current,
      [tab]: { scope: selectionScope, boundary: currentBoundary, tocOrder, request }
    }));
  }

  function matchingList(tab: ExtractionTab, request?: ExtractionListRequest) {
    const entry = lists[tab];
    if (entry?.scope !== selectionScope || entry.boundary !== currentBoundary || entry.tocOrder !== tocOrder) return null;
    if (request && (entry.request.category !== request.category || entry.request.page !== request.page)) return null;
    return entry;
  }

  function listControls(tab: ExtractionTab): ExtractionListControls {
    const request = listRequest(tab);
    return {
      category: request.category,
      pending: matchingList(tab, request) === null,
      changeCategory: (category) => changeListRequest(tab, { category, page: 1 }),
      changePage: (page) => changeListRequest(tab, { category: request.category, page })
    };
  }

  const characterList = matchingList("characters");
  const termList = matchingList("terms");
  const data = characterList?.response && "characters" in characterList.response ? characterList.response : null;
  const termsData = termList?.response && "terms" in termList.response ? termList.response : null;
  const activeRequest = activeTab ? listRequest(activeTab) : null;
  const activeCategory = activeRequest?.category;
  const activePage = activeRequest?.page;
  const visibleList = activeTab && activeRequest ? matchingList(activeTab, activeRequest) : null;
  const legacyMessage = characterList?.legacyMessage ?? termList?.legacyMessage;
  const legacyYaml = scopedJobs?.legacyYaml === true || legacyMessage !== undefined;
  const canGenerate = !legacyYaml && isCharacterSummaryRequestAllowed({
    defaultUpToEpisodeOrder,
    requestedUpToEpisodeOrder,
  });
  const isLoading = open && !legacyYaml && currentBoundary !== null && visibleList?.version !== listVersion;
  const visibleResponse = visibleList?.response;
  let notice: string | null = null;
  if (legacyYaml) {
    notice = legacyMessage ?? "旧形式の人物・用語データがあります。「生成データをクリア」してから再生成してください。";
  } else if (!isLoading && visibleResponse?.status === "partial" && visibleResponse.processedUpToEpisodeIndex !== null && currentBoundary !== null) {
    const name = activeTab === "characters" ? "人物" : "用語";
    const label = (index: string) => formatBoundaryLabel(toc?.episodes.find((item) => item.episodeIndex === index), formatEpisodeOrderLabel(index));
    notice = `${label(visibleResponse.processedUpToEpisodeIndex)}時点までの生成済み${name}一覧を表示しています。`
      + `${label(currentBoundary)}時点まではまだ生成されていません。`;
  }

  const canClear = selectedNovelId !== null && activeJobs.length === 0 &&
    (legacyYaml || data?.status === "ready" || data?.status === "partial" ||
      termsData?.status === "ready" || termsData?.status === "partial" || completedJobs.length > 0);

  function setIncludeCurrentEpisode(include: boolean) {
    onIncludeCurrentEpisodeChange(include);
    const nextEpisodeOrder = currentTocEpisodeIndex + (include ? 1 : 0);
    setRequestedUpToEpisodeIndex(nextEpisodeOrder > 0 ? String(nextEpisodeOrder) : "");
    setSubmittedBoundary(null);
  }

  const loadVisibleList = useEffectEvent(async (
    tab: ExtractionTab, scope: ExtractionSelectionScope, target: EpisodeIndex, order: string, version: number, request: ExtractionListRequest, signal: AbortSignal,
  ) => {
    const previous = matchingList(tab, request);
    if (!scope.novelId || (previous?.version === version && previous.error === null)) return;
    const setSnapshot = (response: ListResponse | null, error: string | null, legacyMessage?: string) => {
      if (signal.aborted || scope.token !== selectionScopeRef.current.token) return;
      setLists((current) => ({ ...current, [tab]: { scope, boundary: target, tocOrder: order, version, request, response, error, legacyMessage } }));
    };
    try {
      const response = tab === "characters"
        ? await fetchCharacterSummary(scope.novelId, target, request, signal)
        : await fetchTerms(scope.novelId, target, request, signal);
      setSnapshot(response, null);
    } catch (error) {
      if (error instanceof ApiResponseError && error.code === "EXTRACTION_LEGACY_YAML") {
        setSnapshot(null, null, error.message);
        return;
      }
      const previousResponse = previous?.response;
      setSnapshot(previousResponse?.status === "ready" || previousResponse?.status === "partial" ? previousResponse : null,
        error instanceof Error ? error.message : "一覧を取得できませんでした。");
    }
  });

  useEffect(() => {
    if (!open || !activeTab || legacyYaml || !selectionScope.novelId || currentBoundary === null || activeCategory === undefined || activePage === undefined) return;
    const controller = new AbortController();
    void loadVisibleList(activeTab, selectionScope, currentBoundary, tocOrder, listVersion, { category: activeCategory, page: activePage }, controller.signal);
    return () => controller.abort();
  }, [activeCategory, activePage, activeTab, currentBoundary, legacyYaml, listVersion, open, selectionScope, tocOrder]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: the refresh counter requests an immediate status check after a mutation.
  useEffect(() => {
    const novelId = selectionScope.novelId;
    if (!open || !novelId) return;
    const controller = new AbortController();
    let timeout: number | undefined;
    let processing = false;

    async function poll() {
      if (novelId === null) return;
      try {
        const next = await fetchExtractionJobs(novelId, controller.signal);
        if (controller.signal.aborted || selectionScope.token !== selectionScopeRef.current.token) return;
        const key = JSON.stringify(next.jobs
          .filter((job) => job.status === "completed")
          .map((job) => [job.jobId, job.finishedAt])
          .sort());
        const known = knownPublicationRef.current;
        if (known?.scope === selectionScope && known.key !== key) {
          setListVersion((version) => version + 1);
        }
        knownPublicationRef.current = { scope: selectionScope, key };
        setJobs({ scope: selectionScope, response: next });
        setJobPollError(null);
        processing = next.jobs.some((job) => isCharacterSummaryProcessingJob(job.status));
      } catch (error) {
        if (controller.signal.aborted || selectionScope.token !== selectionScopeRef.current.token) return;
        setJobPollError(error instanceof Error ? error.message : "抽出履歴を取得できませんでした。");
      }
      if (!controller.signal.aborted) {
        timeout = window.setTimeout(() => void poll(), processing ? ACTIVE_EXTRACTION_POLL_INTERVAL_MS : IDLE_EXTRACTION_POLL_INTERVAL_MS);
      }
    }

    void poll();
    return () => {
      controller.abort();
      if (timeout !== undefined) window.clearTimeout(timeout);
    };
  }, [jobsRefresh, open, selectionScope]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: switching the selected work resets the panel.
  useEffect(() => {
    onClosePanel();
    setLists({});
    setRequests({});
    setJobs(null);
    setError(null);
    setJobPollError(null);
    setRequestedUpToEpisodeIndex("");
    setRequestedGenerationStrategy("parallel_identity");
    setSubmittedBoundary(null);
    setIsSubmitting(false);
    setIsClearing(false);
    setControllingJobId(null);
  }, [selectedNovelId]);

  useEffect(() => {
    if (screenMode !== "reader") onClosePanel();
  }, [onClosePanel, screenMode]);

  useEffect(() => {
    if (!open) return;
    if (defaultUpToEpisodeOrder === null) {
      setRequestedUpToEpisodeIndex("");
      return;
    }
    setRequestedUpToEpisodeIndex((current) => /^\d+$/.test(current) &&
      compareEpisodeIndex(current, defaultUpToEpisodeOrder) <= 0 ? current : defaultUpToEpisodeOrder);
  }, [defaultUpToEpisodeOrder, open]);

  function handleOpen() {
    if (!onOpenPanel()) return;
    if (!open) setRequestedUpToEpisodeIndex(defaultUpToEpisodeOrder ?? "");
    setError(null);
  }

  function handleOpenTerms(initialCategory?: "all" | "place") {
    if (!onOpenTermsPanel()) return;
    if (initialCategory) changeListRequest("terms", { category: initialCategory, page: 1 });
    if (!open) setRequestedUpToEpisodeIndex(defaultUpToEpisodeOrder ?? "");
    setError(null);
  }

  async function handleClear() {
    const scope = selectionScope;
    if (!scope.novelId || activeJobs.length > 0) return;
    setIsClearing(true);
    setError(null);
    try {
      const result = await clearExtraction(scope.novelId);
      if (scope.token !== selectionScopeRef.current.token) return;
      setReaderNotice(result.message);
      setJobs({ scope, response: { jobs: [] } });
      setLists({});
      setListVersion((version) => version + 1);
      setJobsRefresh((version) => version + 1);
    } catch (error) {
      if (scope.token === selectionScopeRef.current.token) {
        setError(error instanceof Error ? error.message : "抽出データをクリアできませんでした。");
      }
    } finally {
      if (scope.token === selectionScopeRef.current.token) setIsClearing(false);
    }
  }

  async function handleGenerate() {
    if (!selectedNovelId || legacyYaml) {
      return;
    }

    const scope = selectionScope;
    const novelId = scope.novelId;
    if (!novelId) {
      return;
    }

    if (
      requestedUpToEpisodeActualIndex === null ||
      !isCharacterSummaryRequestAllowed({
        defaultUpToEpisodeOrder,
        requestedUpToEpisodeOrder,
      })
    ) {
      return;
    }

    setIsSubmitting(true);
    setError(null);
    setJobPollError(null);

    try {
      const result = await submitExtraction(novelId, {
        upToEpisodeIndex: requestedUpToEpisodeActualIndex,
        generationStrategy: requestedGenerationStrategy,
      });
      if (scope.token !== selectionScopeRef.current.token) {
        return;
      }
      setReaderNotice(result.message);
      setSubmittedBoundary({ defaultBoundary: defaultUpToEpisodeOrder, order: requestedUpToEpisodeOrder ?? "" });
      setJobsRefresh((version) => version + 1);
    } catch (submitError) {
      if (scope.token !== selectionScopeRef.current.token) {
        return;
      }
      setError(
        submitError instanceof Error ? submitError.message : "Unknown error",
      );
    } finally {
      if (scope.token === selectionScopeRef.current.token) {
        setIsSubmitting(false);
      }
    }
  }

  async function handleControlJob(jobId: string, action: "pause" | "resume" | "cancel") {
    const scope = selectionScope;
    const novelId = scope.novelId;
    if (!novelId) {
      return;
    }
    setControllingJobId(jobId);
    setError(null);
    try {
      await controlExtractionJob(novelId, jobId, action);
      if (scope.token !== selectionScopeRef.current.token) {
        return;
      }
      setJobsRefresh((version) => version + 1);
    } catch (controlError) {
      if (scope.token === selectionScopeRef.current.token) {
        setError(controlError instanceof Error ? controlError.message : "Unknown error");
      }
    } finally {
      if (scope.token === selectionScopeRef.current.token) {
        setControllingJobId(null);
      }
    }
  }

  return {
    activeJobs,
    canClear,
    canGenerate,
    completedJobs,
    controllingJobId,
    data,
    termsData,
    extractionListControls: { characters: listControls("characters"), terms: listControls("terms") },
    defaultUpToEpisodeOrder,
    error: actionError ?? (legacyYaml ? null : visibleList?.error) ?? jobPollError,
    handleClear,
    handleControlJob,
    handleGenerate,
    handleOpen,
    handleOpenTerms,
    isClearing,
    isLoading,
    isSubmitting,
    includeCurrentEpisode,
    notice,
    requestedGenerationStrategy,
    requestedUpToEpisodeIndex,
    setRequestedGenerationStrategy,
    setIncludeCurrentEpisode,
    setRequestedUpToEpisodeIndex,
  };
}
