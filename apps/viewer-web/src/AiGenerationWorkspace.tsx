import { useTabs } from "./shared/ui";
import { AiJobsView, type AiJobsViewProps } from "./features/ai-generation/AiJobsView";
import { AiPlaygroundView, type AiPlaygroundViewProps } from "./features/ai-generation/AiPlaygroundView";
import { AiSettingsView, type AiSettingsViewProps } from "./features/ai-generation/AiSettingsView";
import { AiUsageView, type AiUsageViewProps } from "./features/ai-generation/AiUsageView";

type AiGenerationPanelView = "settings" | "playground" | "jobs" | "usage";

const workspaceTabs: ReadonlyArray<{ view: AiGenerationPanelView; label: string; qualifier?: string }> = [
  { view: "jobs", label: "AI処理の履歴" },
  { view: "usage", label: "利用状況" },
  { view: "settings", label: "設定" },
  { view: "playground", label: "生成テスト", qualifier: "（開発者向け）" }
];

type Props = {
  activeView: AiGenerationPanelView;
  aiGenerationSummaryLabel: string;
  aiGenerationNotice: string | null;
  onOpenView: (view: AiGenerationPanelView) => void | Promise<void>;
  onClose: () => void;
  settingsViewProps: AiSettingsViewProps;
  playgroundViewProps: AiPlaygroundViewProps;
  jobsViewProps: AiJobsViewProps;
  usageViewProps: AiUsageViewProps;
};

export function AiGenerationWorkspace({
  activeView,
  aiGenerationSummaryLabel,
  aiGenerationNotice,
  onOpenView,
  onClose,
  settingsViewProps,
  playgroundViewProps,
  jobsViewProps,
  usageViewProps
}: Props) {
  const tabs = useTabs(activeView);
  const views = {
    jobs: <AiJobsView {...jobsViewProps} />,
    usage: <AiUsageView {...usageViewProps} />,
    settings: <AiSettingsView {...settingsViewProps} />,
    playground: <AiPlaygroundView {...playgroundViewProps} />
  };

  return (
    <section className="panel ai-workspace-panel" id="ai-generation-workspace">
      <div className="panel-header">
        <div>
          <h2>AI機能</h2>
          <p>{aiGenerationSummaryLabel}</p>
        </div>
        <button className="btn download-cancel-button ai-workspace-close" onClick={onClose} type="button">
          閉じる
        </button>
      </div>

      <div
        aria-label="AI機能の画面"
        className="tabs ai-workspace-tabs"
        role="tablist" {...tabs.listProps}
      >
        {workspaceTabs.map(({ view, label, qualifier }) => (
          <button
            aria-controls={`ai-workspace-panel-${view}`}
            {...tabs.tabProps(view)}
            id={`ai-workspace-tab-${view}`}
            key={view}
            onClick={() => void onOpenView(view)}
            type="button"
          >
            {label}
            {qualifier ? <><wbr /><span className="ai-workspace-tab-qualifier">{qualifier}</span></> : null}
          </button>
        ))}
      </div>

      {aiGenerationNotice ? <p className="message">{aiGenerationNotice}</p> : null}

      {workspaceTabs.map(({ view }) => (
        <div
          aria-labelledby={`ai-workspace-tab-${view}`}
          hidden={activeView !== view}
          id={`ai-workspace-panel-${view}`}
          key={view}
          role="tabpanel"
          // biome-ignore lint/a11y/noNoninteractiveTabindex: The APG tabs pattern makes panels with non-focusable opening content tabbable.
          tabIndex={0}
        >
          {activeView === view ? views[view] : null}
        </div>
      ))}
    </section>
  );
}
