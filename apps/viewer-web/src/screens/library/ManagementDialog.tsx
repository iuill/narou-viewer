import { useLayoutEffect, useRef } from "react";
import { AiGenerationWorkspace } from "../../AiGenerationWorkspace";
import { LibraryPanel } from "../../LibraryPanel";
import { useTabs } from "../../shared/ui";
import type { LibraryShellProps } from "../LibraryShell";
import { StatusPanel } from "./StatusPanel";

const managementTabs = [
  { id: "download", label: "ダウンロード" },
  { id: "ai", label: "AI機能" },
  { id: "management", label: "ライブラリ管理" },
  { id: "status", label: "動作状況" }
] as const;
export type ManagementTab = typeof managementTabs[number]["id"];

type Indicator = number | "!";

export function ManagementBadge({ value }: { value?: Indicator }) {
  if (!value) return null;
  return <small className="management-badge" data-warning={value === "!"}>{value}</small>;
}

type Props = Pick<LibraryShellProps, "libraryScreenProps" | "aiGeneration" | "queue" | "status"> & {
  active: ManagementTab;
  indicators: Partial<Record<ManagementTab, Indicator>>;
  onSelect: (tab: ManagementTab) => void;
  onClose: () => void;
};

export function ManagementDialog({ active, indicators, onSelect, onClose, libraryScreenProps, aiGeneration, queue, status }: Props) {
  const ref = useRef<HTMLDialogElement>(null);
  const tabs = useTabs(active);
  const { workspaceProps, runtimeErrorDetail } = aiGeneration;
  const { activeView, jobsViewProps } = workspaceProps;

  useLayoutEffect(() => {
    const dialog = ref.current;
    dialog?.showModal();
    return () => dialog?.close();
  }, []);

  function showProgress() {
    onSelect("download");
    window.requestAnimationFrame(() => {
      ref.current?.querySelector<HTMLButtonElement>("#management-tab-download")?.focus({ preventScroll: true });
      ref.current?.querySelector("#library-queue-progress")?.scrollIntoView({ block: "start" });
    });
  }

  return (
    <dialog
      aria-labelledby="management-heading"
      className="overlay overlay--dialog management-dialog"
      onCancel={(event) => {
        if (event.target !== event.currentTarget) return;
        event.preventDefault();
        onClose();
      }}
      ref={ref}
    >
      <header className="panel-header">
        <h2 id="management-heading">管理</h2>
        <button className="btn" type="button" aria-label="管理パネルを閉じる" onClick={onClose}>閉じる</button>
      </header>
      <div className="tabs management-tabs" role="tablist" aria-label="管理画面" {...tabs.listProps}>
        {managementTabs.map(({ id, label }) => (
          <button
            key={id}
            type="button"
            {...tabs.tabProps(id)}
            id={`management-tab-${id}`}
            aria-label={label}
            aria-description={indicators[id] === "!" ? "要確認" : indicators[id] ? `${indicators[id]}件` : undefined}
            aria-controls={`management-content-${id}`}
            onClick={() => onSelect(id)}
          >
            {id === "management" ? <><span className="management-prefix">ライブラリ</span>管理</> : label}
            <ManagementBadge value={indicators[id]} />
          </button>
        ))}
      </div>
      {managementTabs.map(({ id }) => (
        <div
          className="management-body scroll-area"
          key={id}
          role="tabpanel"
          aria-labelledby={`management-tab-${id}`}
          id={`management-content-${id}`}
          hidden={id !== active}
        >
          {id === active && (
            <>
              {status.error ? <p role="alert" className="message error">{status.error}</p> : null}
              {id === "status" ? (
                <StatusPanel queue={queue} status={status} onScrollToQueueProgress={showProgress} />
              ) : id === "ai" ? (
                <>
                  {runtimeErrorDetail ? <p className="message error">{runtimeErrorDetail}</p> : null}
                  {activeView && (
                    <AiGenerationWorkspace
                      {...workspaceProps}
                      activeView={activeView}
                      jobsViewProps={{
                        ...jobsViewProps,
                        onOpenNovelFromJob: (novelId) => {
                          onClose();
                          jobsViewProps.onOpenNovelFromJob(novelId);
                        }
                      }}
                    />
                  )}
                </>
              ) : (
                <LibraryPanel {...libraryScreenProps.libraryPanelProps} section={id} />
              )}
            </>
          )}
        </div>
      ))}
    </dialog>
  );
}
