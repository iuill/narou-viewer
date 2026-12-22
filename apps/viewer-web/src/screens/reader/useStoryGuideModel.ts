import { useEffect, useState } from "react";
import type { useReaderPanels } from "../../hooks/useReaderPanels";
import type { useReaderDerivedState } from "./useReaderDerivedState";
import type { ReaderScreenModel } from "../ReaderShell";
import { resolveVolumeBoundary } from "../../features/reader/SpoilerBoundaryControl";
import { formatBoundaryLabel } from "../../features/reader/episodeLabels";
import { useExtraction } from "../../hooks/useExtraction";

type StoryGuideOptions = Pick<Parameters<typeof useExtraction>[0], "screenMode" | "selectedNovelId" | "setReaderNotice" | "toc"> &
  Pick<ReturnType<typeof useReaderDerivedState>, "currentTocEpisodeIndex" | "episodeDisplayLookup" | "formatCharacterSummaryEpisodeOrder"> & {
    panels: Pick<ReturnType<typeof useReaderPanels>,
      "closeExtractionPanel" | "storyGuideTab" | "lastStoryGuideTab" | "openWorldMap" | "setWorldMapDirty" | "openCharacterSummaryPanel" | "openTermsPanel">;
  };

export function useStoryGuideModel({
  panels,
  currentTocEpisodeIndex,
  episodeDisplayLookup,
  formatCharacterSummaryEpisodeOrder,
  screenMode,
  selectedNovelId,
  setReaderNotice,
  toc
}: StoryGuideOptions) {
  const {
    closeExtractionPanel,
    storyGuideTab,
    lastStoryGuideTab,
    openWorldMap,
    setWorldMapDirty,
    openCharacterSummaryPanel,
    openTermsPanel
  } = panels;
  const [previousVolume, setPreviousVolume] = useState(false);
  const [spoilerIncludeCurrentEpisode, setSharedIncludeCurrentEpisode] = useState(false);

  // biome-ignore lint/correctness/useExhaustiveDependencies: reset the shared boundary when changing books or leaving the reader.
  useEffect(() => {
    setSharedIncludeCurrentEpisode(false);
    setPreviousVolume(false);
  }, [selectedNovelId, screenMode]);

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

  return {
    handleOpenStoryGuide,
    isStoryGuideOpen: storyGuideTab !== null,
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
    } satisfies ReaderScreenModel["extraction"]
  };
}
