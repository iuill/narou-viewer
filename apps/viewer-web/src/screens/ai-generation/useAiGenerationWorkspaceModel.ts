import type { useAiSettings } from "../../features/ai-generation/useAiSettings";
import type { AiGenerationWorkspaceProps } from "../../AiGenerationWorkspace";
import type { NovelSummary } from "../../features/library/types";
import type { RuntimeStatusService } from "../../features/runtime/types";
import { useAiGeneration } from "../../hooks/useAiGeneration";

type UseAiGenerationWorkspaceModelInput = {
  isPaused: boolean;
  libraryReloadKey: number;
  novels: NovelSummary[];
  onOpenNovelFromJob: (novelId: string) => void;
  settings: ReturnType<typeof useAiSettings>;
  runtimeService: RuntimeStatusService | null;
  selectedNovelId: string | null;
};

export type AiGenerationWorkspaceModel = {
  activeJobsCount: number;
  failedJobsCount: number;
  runtimeErrorDetail: string | null;
  workspaceProps: Omit<AiGenerationWorkspaceProps, "activeView"> & {
    activeView: AiGenerationWorkspaceProps["activeView"] | null;
    onClose: () => void;
  };
};

export function useAiGenerationWorkspaceModel({
  isPaused,
  libraryReloadKey,
  novels,
  onOpenNovelFromJob,
  settings,
  runtimeService,
  selectedNovelId
}: UseAiGenerationWorkspaceModelInput): AiGenerationWorkspaceModel {
  const aiGeneration = useAiGeneration({
    isPaused,
    libraryReloadKey,
    novels,
    settings,
    selectedNovelId
  });
  return {
    activeJobsCount: aiGeneration.activeJobs.length,
    failedJobsCount: aiGeneration.failedJobs.filter((job) => !job.kind || job.kind === "extraction").length,
    runtimeErrorDetail: runtimeService?.status === "error" ? runtimeService.detail : null,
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
    }
  };
}
