import type { useAiSettings } from "../../features/ai-generation/useAiSettings";
import { type RefObject, useCallback, useRef } from "react";
import type { AiGenerationWorkspaceHostProps } from "../../AiGenerationWorkspaceHost";
import type { NovelSummary } from "../../features/library/types";
import type { RuntimeStatusService } from "../../features/runtime/types";
import { type AiGenerationPanelView, useAiGeneration } from "../../hooks/useAiGeneration";
import type { LibraryShellProps } from "../LibraryShell";

type UseAiGenerationWorkspaceModelInput = {
  isMobileLibraryViewport: boolean;
  isPanelOpen: boolean;
  isPaused: boolean;
  libraryReloadKey: number;
  novels: NovelSummary[];
  onClosePanel: () => void;
  onOpenNovelFromJob: (novelId: string) => void;
  panelRef: RefObject<HTMLDivElement | null>;
  settings: ReturnType<typeof useAiSettings>;
  runtimeService: RuntimeStatusService | null;
  selectedNovelId: string | null;
  setIsPanelOpen: (value: boolean | ((current: boolean) => boolean)) => void;
};

export type AiGenerationWorkspaceModel = {
  menu: LibraryShellProps["aiGeneration"];
  workspaceProps: AiGenerationWorkspaceHostProps;
  workspaceRef: RefObject<HTMLDivElement | null>;
};

export function useAiGenerationWorkspaceModel({
  isMobileLibraryViewport,
  isPanelOpen,
  isPaused,
  libraryReloadKey,
  novels,
  onClosePanel,
  onOpenNovelFromJob,
  settings,
  runtimeService,
  selectedNovelId,
  panelRef,
  setIsPanelOpen
}: UseAiGenerationWorkspaceModelInput): AiGenerationWorkspaceModel {
  const aiGeneration = useAiGeneration({
    isPaused,
    libraryReloadKey,
    novels,
    settings,
    selectedNovelId
  });
  const workspaceRef = useRef<HTMLDivElement | null>(null);
  const moveToWorkspace = useCallback(() => {
    if (!isMobileLibraryViewport) {
      return;
    }

    window.requestAnimationFrame(() => {
      const workspace = workspaceRef.current;
      workspace?.scrollIntoView({ behavior: "smooth", block: "start" });
      workspace?.focus({ preventScroll: true });
    });
  }, [isMobileLibraryViewport]);
  const handleOpenView = useCallback(
    async (view: AiGenerationPanelView) => {
      onClosePanel();
      const openPromise = aiGeneration.openView(view);
      moveToWorkspace();
      await openPromise;
    },
    [aiGeneration.openView, moveToWorkspace, onClosePanel]
  );

  return {
    menu: {
      activeSettingsProfileUpdatedAt: aiGeneration.activeSettingsProfile?.updatedAt ?? null,
      activeJobsCount: aiGeneration.activeJobs.length,
      failedJobsCount: aiGeneration.failedJobs.filter((job) => !job.kind || job.kind === "extraction").length,
      isOpen: isPanelOpen,
      jobsError: aiGeneration.jobsError,
      onOpenView: handleOpenView,
      panelRef,
      runtimeErrorDetail: runtimeService?.status === "error" ? runtimeService.detail : null,
      setIsOpen: setIsPanelOpen,
      settingsError: aiGeneration.settingsError,
      summaryLabel: aiGeneration.summaryLabel,
      triggerStatus: runtimeService?.status ?? "loading"
    },
    workspaceProps: {
      activeView: aiGeneration.activeView,
      aiGenerationNotice: aiGeneration.notice,
      aiGenerationSummaryLabel: aiGeneration.summaryLabel,
      jobsViewProps: {
        aiGenerationActiveJobsCount: aiGeneration.activeJobs.length,
        aiGenerationCompletedJobsCount: aiGeneration.completedJobs.length,
        aiGenerationFailedJobsCount: aiGeneration.failedJobs.length,
        aiGenerationJobFilter: aiGeneration.jobFilter,
        aiGenerationJobsError: aiGeneration.jobsError,
        hasAiGenerationJobs: aiGeneration.hasJobs,
        isAiGenerationJobsLoading: aiGeneration.isJobsLoading,
        controllingJobId: aiGeneration.controllingJobId,
        onControlJob: aiGeneration.controlJob,
        onOpenNovelFromJob,
        onSetAiGenerationJobFilter: aiGeneration.setJobFilter,
        visibleAiGenerationJobs: aiGeneration.visibleJobs
      },
      onClose: () => aiGeneration.setActiveView(null),
      onOpenView: aiGeneration.openView,
      playgroundViewProps: {
        aiGenerationPlaygroundBatchTimings: aiGeneration.playgroundBatchTimings,
        aiGenerationPlaygroundError: aiGeneration.playgroundError,
        aiGenerationPlaygroundMaxEpisodeIndex: aiGeneration.playgroundMaxEpisodeIndex,
        aiGenerationPlaygroundNovelId: aiGeneration.playgroundNovelId,
        aiGenerationPlaygroundProfileId: aiGeneration.playgroundProfileId,
        aiGenerationPlaygroundProgress: aiGeneration.playgroundProgress,
        aiGenerationPlaygroundPromptPreview: aiGeneration.playgroundPromptPreview,
        aiGenerationPlaygroundResponseJson: aiGeneration.playgroundResponseJson,
        aiGenerationPlaygroundResult: aiGeneration.playgroundResult,
        aiGenerationPlaygroundUpToEpisodeIndex: aiGeneration.playgroundUpToEpisodeIndex,
        aiGenerationProfileDrafts: aiGeneration.profileDrafts,
        isAiGenerationPlaygroundRunning: aiGeneration.isPlaygroundRunning,
        novels,
        onRunAiGenerationPlayground: aiGeneration.runPlayground,
        onSetAiGenerationPlaygroundNovelId: aiGeneration.setPlaygroundNovelId,
        onSetAiGenerationPlaygroundProfileId: aiGeneration.setPlaygroundProfileId,
        onSetAiGenerationPlaygroundUpToEpisodeIndex: aiGeneration.setPlaygroundUpToEpisodeIndex
      },
      settingsViewProps: {
        aiGenerationPreferredMode: aiGeneration.preferredMode,
        aiGenerationProfileDrafts: aiGeneration.profileDrafts,
        aiGenerationSettings: aiGeneration.settings,
        aiGenerationSettingsError: aiGeneration.settingsError,
        aiGenerationSharedGoogleBooksDraft: aiGeneration.sharedGoogleBooksDraft,
        aiGenerationSharedOpenRouterDraft: aiGeneration.sharedOpenRouterDraft,
        extractionStrategyModelsDraft: aiGeneration.extractionStrategyModelsDraft,
        extractionRuntimeDraft: aiGeneration.extractionRuntimeDraft,
        defaultAiGenerationProfileDraft: aiGeneration.defaultProfileDraft,
        editingAiGenerationProfileDraft: aiGeneration.editingProfileDraft,
        editingAiGenerationProfileId: aiGeneration.editingProfileId,
        isAiGenerationModeSaving: aiGeneration.isModeSaving,
        isAiGenerationSettingsLoading: aiGeneration.isSettingsLoading,
        isAiGenerationSettingsSaving: aiGeneration.isSettingsSaving,
        onAddAiGenerationProfile: aiGeneration.addProfile,
        onAiGenerationPreferredModeChange: aiGeneration.changePreferredMode,
        onRemoveAiGenerationProfile: aiGeneration.removeProfile,
        onSaveAiGenerationSettings: aiGeneration.saveSettings,
        onSelectEditingAiGenerationProfile: aiGeneration.setEditingProfileId,
        onSetExtractionStrategyModelsDraft: aiGeneration.setExtractionStrategyModelsDraft,
        onSetExtractionRuntimeDraft: aiGeneration.setExtractionRuntimeDraft,
        onSetSelectedAiGenerationProfileId: aiGeneration.setSelectedProfileId,
        onToggleAiGenerationHelp: aiGeneration.toggleHelp,
        onUpdateAiGenerationProfileDraft: aiGeneration.updateProfileDraft,
        onUpdateAiGenerationSharedGoogleBooksDraft: aiGeneration.updateSharedGoogleBooksDraft,
        onUpdateAiGenerationSharedOpenRouterDraft: aiGeneration.updateSharedOpenRouterDraft,
        openAiGenerationHelpKey: aiGeneration.openHelpKey,
        selectedAiGenerationProfileId: aiGeneration.selectedProfileId
      },
      usageViewProps: {
        aiUsage: aiGeneration.usage,
        aiUsageError: aiGeneration.usageError,
        isAiUsageLoading: aiGeneration.isUsageLoading
      }
    },
    workspaceRef
  };
}
