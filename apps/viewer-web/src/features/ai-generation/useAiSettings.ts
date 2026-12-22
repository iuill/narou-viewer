import { useCallback, useMemo, useRef, useState } from "react";
import { fetchAiGenerationSettings, putAiGenerationPreferredMode, putAiGenerationSettings } from "./api";
import type { AiGenerationSettingsResponse } from "./types";
import type { RuntimeStatusResponse } from "../runtime/types";
import {
  createAiGenerationProfileDraft,
  getActiveAiGenerationSettingsProfile,
  getAiGenerationModeLabel,
  getAiGenerationSummary,
  getAiGenerationTriggerSummary,
  toAiGenerationProfileDraft,
  toAiGenerationSharedProviderDraft,
  type ExtractionStrategyModelsDraft,
  type ExtractionRuntimeDraft,
  type AiGenerationHelpKey,
  type AiGenerationProfileDraft,
  type AiGenerationSharedProviderDraft
} from "./model";

export function useAiSettings({
  refreshRuntimeStatus,
  runtimeStatus
}: {
  refreshRuntimeStatus: () => Promise<RuntimeStatusResponse | null>;
  runtimeStatus: RuntimeStatusResponse | null;
}) {
  const [settings, setSettings] = useState<AiGenerationSettingsResponse | null>(null);
  const [settingsError, setSettingsError] = useState<string | null>(null);
  const [isSettingsLoading, setIsSettingsLoading] = useState(false);
  const [isSettingsSaving, setIsSettingsSaving] = useState(false);
  const [isModeSaving, setIsModeSaving] = useState(false);
  const [preferredMode, setPreferredMode] = useState<"llm" | "heuristic">("heuristic");
  const [sharedOpenRouterDraft, setSharedOpenRouterDraft] = useState<AiGenerationSharedProviderDraft>({
    provider: "openrouter",
    apiKeyInput: "",
    apiKeyMasked: null,
    hasApiKey: false,
    updatedAt: null
  });
  const [sharedGoogleBooksDraft, setSharedGoogleBooksDraft] = useState<AiGenerationSharedProviderDraft>({
    provider: "googleBooks",
    apiKeyInput: "",
    apiKeyMasked: null,
    hasApiKey: false,
    updatedAt: null
  });
  const [profileDrafts, setProfileDrafts] = useState<AiGenerationProfileDraft[]>([]);
  const [extractionStrategyModelsDraft, setExtractionStrategyModelsDraft] = useState<ExtractionStrategyModelsDraft>({
    nameDiscoveryModelId: "",
    fallbackModelId: "",
    fallbackModel2Id: ""
  });
  const [extractionRuntimeDraft, setExtractionRuntimeDraft] = useState<ExtractionRuntimeDraft>({
    parallelRequestConcurrency: 0
  });
  const [selectedProfileId, setSelectedProfileId] = useState("");
  const [editingProfileId, setEditingProfileId] = useState("");
  const [openHelpKey, setOpenHelpKey] = useState<AiGenerationHelpKey | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const summaryLabel = useMemo(() => getAiGenerationSummary(settings, runtimeStatus), [settings, runtimeStatus]);
  const triggerSummaryLabel = useMemo(
    () => getAiGenerationTriggerSummary(settings, runtimeStatus),
    [settings, runtimeStatus]
  );
  const activeSettingsProfile = useMemo(() => getActiveAiGenerationSettingsProfile(settings), [settings]);

  // Opening settings can overlap the initial fetch. Only the latest read may
  // update the form, and writes must not race a refresh from another view.
  const activeRequest = useRef<symbol | "saving" | null>(null);
  const loadSettings = useCallback(async () => {
    if (activeRequest.current === "saving") return;
    const request = Symbol();
    activeRequest.current = request;
    setIsSettingsLoading(true);
    try {
      const nextSettings = await fetchAiGenerationSettings();
      if (activeRequest.current !== request) return;
      setSettings(nextSettings);
      setPreferredMode(nextSettings.preferredMode);
      setSettingsError(null);
    } catch (loadError) {
      if (activeRequest.current !== request) return;
      setSettingsError(loadError instanceof Error ? loadError.message : "Unknown error");
    } finally {
      if (activeRequest.current === request) {
        activeRequest.current = null;
        setIsSettingsLoading(false);
      }
    }
  }, []);

  const applySettings = useCallback((nextSettings: AiGenerationSettingsResponse["settings"]) => {
    setSharedOpenRouterDraft(toAiGenerationSharedProviderDraft(nextSettings.sharedProviders?.openrouter));
    setSharedGoogleBooksDraft(
      toAiGenerationSharedProviderDraft(nextSettings.sharedProviders?.googleBooks, "googleBooks")
    );
    const nextDrafts = nextSettings.profiles.map((profile) => toAiGenerationProfileDraft(profile));
    setProfileDrafts(nextDrafts);
    setExtractionStrategyModelsDraft({
      nameDiscoveryModelId: nextSettings.extractionStrategyModels?.nameDiscoveryModelId ?? "",
      fallbackModelId: nextSettings.extractionStrategyModels?.fallbackModelId ?? "",
      fallbackModel2Id: nextSettings.extractionStrategyModels?.fallbackModel2Id ?? ""
    });
    setExtractionRuntimeDraft({
      parallelRequestConcurrency: nextSettings.extractionRuntime?.parallelRequestConcurrency ?? 0
    });
    const nextSelectedProfileId = nextSettings.selectedProfileId ?? nextSettings.profiles[0]?.id ?? "";
    setSelectedProfileId(nextSelectedProfileId);
    setEditingProfileId((current) => (current && nextDrafts.some((profile) => profile.id === current) ? current : nextSelectedProfileId));
    return { nextDrafts, nextSelectedProfileId };
  }, []);

  const updateProfileDraft = useCallback(
    (profileId: string, updater: (current: AiGenerationProfileDraft) => AiGenerationProfileDraft) => {
      setProfileDrafts((current) => current.map((profile) => (profile.id === profileId ? updater(profile) : profile)));
    },
    []
  );

  const updateSharedOpenRouterDraft = useCallback(
    (updater: (current: AiGenerationSharedProviderDraft) => AiGenerationSharedProviderDraft) => {
      setSharedOpenRouterDraft((current) => updater(current));
    },
    []
  );

  const updateSharedGoogleBooksDraft = useCallback(
    (updater: (current: AiGenerationSharedProviderDraft) => AiGenerationSharedProviderDraft) => {
      setSharedGoogleBooksDraft((current) => updater(current));
    },
    []
  );

  const addProfile = useCallback(() => {
    const nextProfile = createAiGenerationProfileDraft(profileDrafts.length);

    setProfileDrafts((current) => [...current, nextProfile]);
    setEditingProfileId(nextProfile.id);
  }, [profileDrafts.length]);

  const toggleHelp = useCallback((helpKey: AiGenerationHelpKey) => {
    setOpenHelpKey((current) => (current === helpKey ? null : helpKey));
  }, []);

  const changePreferredMode = useCallback(
    async (nextMode: "llm" | "heuristic") => {
      if (nextMode === preferredMode || activeRequest.current !== null) {
        return;
      }

      activeRequest.current = "saving";
      const previousMode = preferredMode;
      setPreferredMode(nextMode);
      setIsModeSaving(true);
      setSettingsError(null);
      setNotice(null);

      try {
        const payload = await putAiGenerationPreferredMode(nextMode);
        setPreferredMode(payload.preferredMode);
        setSettings((current) => current && {
          ...current,
          preferredMode: payload.preferredMode,
          effectiveGenerationMode: payload.effectiveGenerationMode
        });
        if (payload.preferredMode === "heuristic") {
          setSettingsError(null);
        }
        try {
          await refreshRuntimeStatus();
        } catch (runtimeStatusError) {
          console.warn("Failed to refresh runtime status after updating AI generation mode.", runtimeStatusError);
        }
        setNotice("連携モードを更新しました。");
      } catch (saveError) {
        setPreferredMode(previousMode);
        setSettingsError(saveError instanceof Error ? saveError.message : "Unknown error");
      } finally {
        activeRequest.current = null;
        setIsModeSaving(false);
      }
    },
    [preferredMode, refreshRuntimeStatus]
  );

  const saveSettings = useCallback(async () => {
    if (activeRequest.current !== null) return;
    activeRequest.current = "saving";
    setIsSettingsSaving(true);
    setSettingsError(null);
    setNotice(null);

    try {
      if (profileDrafts.length === 0) {
        throw new Error("少なくとも1つのプロファイルが必要です。");
      }

      const nextSettings = await putAiGenerationSettings({
        selectedProfileId,
        sharedProviders: {
          openrouter: {
            ...(sharedOpenRouterDraft.apiKeyInput.trim().length > 0
              ? { apiKey: sharedOpenRouterDraft.apiKeyInput.trim() }
              : {})
          },
          googleBooks: {
            ...(sharedGoogleBooksDraft.apiKeyInput.trim().length > 0
              ? { apiKey: sharedGoogleBooksDraft.apiKeyInput.trim() }
              : {})
          }
        },
        profiles: profileDrafts.map((profile) => ({
          id: profile.id,
          label: profile.label.trim(),
          provider: profile.provider,
          credentials: {
            source: profile.apiKeySource,
            ...(profile.apiKeySource === "custom" && profile.apiKeyInput.trim().length > 0
              ? { apiKey: profile.apiKeyInput.trim() }
              : {})
          },
          modelId: profile.modelId.trim() || null,
          ...(profile.imageModel !== undefined ? { imageModel: profile.imageModel.trim() || null } : {}),
          providerOrder: profile.providerOrder,
          allowFallbacks: profile.allowFallbacks,
          requireParameters: profile.requireParameters
        })),
        extractionStrategyModels: {
          nameDiscoveryModelId: extractionStrategyModelsDraft.nameDiscoveryModelId.trim() || null,
          fallbackModelId: extractionStrategyModelsDraft.fallbackModelId.trim() || null,
          fallbackModel2Id: extractionStrategyModelsDraft.fallbackModel2Id.trim() || null
        },
        extractionRuntime: {
          parallelRequestConcurrency: extractionRuntimeDraft.parallelRequestConcurrency
        }
      });
      setSettings(nextSettings);
      setPreferredMode(nextSettings.preferredMode);
      try {
        await refreshRuntimeStatus();
      } catch (runtimeStatusError) {
        console.warn("Failed to refresh runtime status after saving AI generation settings.", runtimeStatusError);
      }
      setNotice("プロファイル設定を保存しました。");
    } catch (saveError) {
      setSettingsError(saveError instanceof Error ? saveError.message : "Unknown error");
    } finally {
      activeRequest.current = null;
      setIsSettingsSaving(false);
    }
  }, [
    extractionStrategyModelsDraft.nameDiscoveryModelId,
    extractionStrategyModelsDraft.fallbackModelId,
    extractionStrategyModelsDraft.fallbackModel2Id,
    extractionRuntimeDraft.parallelRequestConcurrency,
    profileDrafts,
    refreshRuntimeStatus,
    selectedProfileId,
    sharedGoogleBooksDraft.apiKeyInput,
    sharedOpenRouterDraft.apiKeyInput
  ]);

  const isReaderAiAssistantAvailable = settings?.effectiveGenerationMode === "openrouter";
  const readerAiAssistantUnavailableMessage = isReaderAiAssistantAvailable
    ? null
    : settingsError
      ? "読書AIの利用可否を確認できません。AI機能の設定を確認してください。"
      : settings
        ? `読書AIはLLM連携時のみ利用できます。現在の生成方法は${getAiGenerationModeLabel(settings.effectiveGenerationMode)}です。AI機能の設定でOpenRouter APIキーとモデルを設定してください。`
        : "読書AIの利用可否を確認しています。";

  return {
    readerAiAssistant: {
      isAvailable: isReaderAiAssistantAvailable,
      unavailableMessage: readerAiAssistantUnavailableMessage
    },
    activeSettingsProfile,
    addProfile,
    applySettings,
    changePreferredMode,
    extractionStrategyModelsDraft,
    extractionRuntimeDraft,
    editingProfileId,
    isModeSaving,
    isSettingsLoading,
    isSettingsSaving,
    loadSettings,
    notice,
    openHelpKey,
    preferredMode,
    profileDrafts,
    saveSettings,
    selectedProfileId,
    setEditingProfileId,
    setNotice,
    setProfileDrafts,
    setSelectedProfileId,
    setExtractionStrategyModelsDraft,
    setExtractionRuntimeDraft,
    settings,
    settingsError,
    sharedGoogleBooksDraft,
    sharedOpenRouterDraft,
    summaryLabel,
    toggleHelp,
    triggerSummaryLabel,
    updateProfileDraft,
    updateSharedGoogleBooksDraft,
    updateSharedOpenRouterDraft
  };
}
