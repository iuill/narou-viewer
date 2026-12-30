import { type KeyboardEvent, useRef } from "react";
import { useMobileLibraryViewport } from "./hooks/useMobileLibraryViewport";
import { AiJobsView, type AiJobsViewProps } from "./features/ai-generation/AiJobsView";
import { AiPlaygroundView, type AiPlaygroundViewProps } from "./features/ai-generation/AiPlaygroundView";
import { AiSettingsView, type AiSettingsViewProps } from "./features/ai-generation/AiSettingsView";
import { AiUsageView, type AiUsageViewProps } from "./features/ai-generation/AiUsageView";

type AiGenerationPanelView = "settings" | "playground" | "jobs" | "usage";

const workspaceViews: ReadonlyArray<{ view: AiGenerationPanelView; label: string; qualifier?: string }> = [
  { view: "jobs", label: "AI処理の履歴" },
  { view: "usage", label: "利用状況" },
  { view: "settings", label: "設定" },
  { view: "playground", label: "生成テスト", qualifier: "（開発者向け）" }
];

// 矢印ではフォーカスだけを移し、データ取得は項目を決定した時に行う。
function moveViewFocus(event: KeyboardEvent<HTMLButtonElement>) {
  const buttons = Array.from(event.currentTarget.parentElement?.querySelectorAll("button") ?? []);
  const index = buttons.indexOf(event.currentTarget);
  if (index < 0) return;
  let next: number;
  switch (event.key) {
    case "ArrowUp":
    case "ArrowLeft": next = (index + buttons.length - 1) % buttons.length; break;
    case "ArrowDown":
    case "ArrowRight": next = (index + 1) % buttons.length; break;
    case "Home": next = 0; break;
    case "End": next = buttons.length - 1; break;
    default: return;
  }
  event.preventDefault();
  buttons[next]?.focus();
}

export type AiGenerationWorkspaceProps = {
  activeView: AiGenerationPanelView;
  aiGenerationSummaryLabel: string;
  aiGenerationNotice: string | null;
  onOpenView: (view: AiGenerationPanelView) => void | Promise<void>;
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
  settingsViewProps,
  playgroundViewProps,
  jobsViewProps,
  usageViewProps
}: AiGenerationWorkspaceProps) {
  const compact = useMobileLibraryViewport();
  const workspace = useRef<HTMLElement>(null);
  const views = {
    jobs: <AiJobsView {...jobsViewProps} />,
    usage: <AiUsageView {...usageViewProps} />,
    settings: <AiSettingsView {...settingsViewProps} />,
    playground: <AiPlaygroundView {...playgroundViewProps} />
  };

  function openView(view: AiGenerationPanelView) {
    const body = workspace.current?.closest(".management-body");
    if (body) body.scrollTop = 0;
    void onOpenView(view);
  }

  return (
    <section className="ai-workspace-panel" aria-label="AI機能" id="ai-generation-workspace" ref={workspace}>
      <div className="ai-workspace-navigation">
        {compact ? (
          <label className="ai-workspace-picker">
            <span>画面</span>
            <select
              aria-label="AI機能の画面"
              aria-controls={`ai-workspace-panel-${activeView}`}
              className="select-field"
              id="ai-workspace-view"
              value={activeView}
              onChange={(event) => openView(event.currentTarget.value as AiGenerationPanelView)}
            >
              {workspaceViews.map(({ view, label, qualifier }) => (
                <option key={view} value={view}>{label}{qualifier}</option>
              ))}
            </select>
          </label>
        ) : (
          <nav aria-label="AI機能の画面" className="ai-workspace-menu">
            {workspaceViews.map(({ view, label, qualifier }) => (
              <button
                aria-current={activeView === view ? "page" : undefined}
                aria-label={qualifier ? label + qualifier : undefined}
                aria-controls={`ai-workspace-panel-${view}`}
                id={`ai-workspace-view-${view}`}
                key={view}
                onClick={() => openView(view)}
                onKeyDown={moveViewFocus}
                type="button"
              >
                {label}
                {qualifier && <small>{qualifier}</small>}
              </button>
            ))}
          </nav>
        )}
        <p className="ai-workspace-summary">{aiGenerationSummaryLabel}</p>
      </div>
      <div className="ai-workspace-content">
        {aiGenerationNotice ? <p className="message">{aiGenerationNotice}</p> : null}
        {workspaceViews.map(({ view, label, qualifier }) => (
          <section
            aria-label={label + (qualifier ?? "")}
            hidden={activeView !== view}
            id={`ai-workspace-panel-${view}`}
            key={view}
          >
            {activeView === view ? views[view] : null}
          </section>
        ))}
      </div>
    </section>
  );
}
