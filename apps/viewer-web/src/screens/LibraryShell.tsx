import { type ComponentProps, useLayoutEffect, useRef, useState } from "react";
import { LibraryScreen } from "../LibraryScreen";
import type { AiGenerationWorkspaceModel } from "./ai-generation/useAiGenerationWorkspaceModel";
import { ManagementBadge, ManagementDialog, type ManagementTab } from "./library/ManagementDialog";
import type { QueuePanelProps } from "./library/QueuePanel";
import type { LibraryStatusPanelProps } from "./library/StatusPanel";

export type LibraryScreenShellProps = ComponentProps<typeof LibraryScreen>;

export type LibraryShellProps = {
  aiGeneration: AiGenerationWorkspaceModel;
  isMobileLibraryViewport: boolean;
  libraryScreenProps: LibraryScreenShellProps;
  onBackToLibrary: () => void;
  queue: QueuePanelProps;
  status: LibraryStatusPanelProps;
};

export function LibraryShell({
  aiGeneration,
  isMobileLibraryViewport,
  libraryScreenProps,
  onBackToLibrary,
  queue,
  status
}: LibraryShellProps) {
  const { clientUpdateRequired, error, googleBooksConfigNotice, viewerBuildCommitDate, viewerBuildSummary } = status;
  const { fetcherUpdateNotice } = queue;
  const [active, setActive] = useState<ManagementTab | null>(null);
  const opener = useRef<HTMLButtonElement | null>(null);

  function selectTab(tab: ManagementTab) {
    setActive(tab);
    if (tab === "ai" && !aiGeneration.workspaceProps.activeView) {
      void aiGeneration.workspaceProps.onOpenView("jobs");
    }
  }

  function closeManagement() {
    setActive(null);
    aiGeneration.workspaceProps.onClose();
  }

  useLayoutEffect(() => {
    if (!active && opener.current) {
      opener.current.focus({ preventScroll: true });
      opener.current = null;
    }
  }, [active]);

  const downloads = queue.fetcherQueue?.total ?? 0;
  const jobs = aiGeneration.activeJobsCount;
  const aiWarning = Boolean(aiGeneration.runtimeErrorDetail || aiGeneration.failedJobsCount);
  const statusWarning = status.runtimeStatus && status.runtimeStatus.status !== "ok";
  const indicators = {
    download: downloads,
    ai: aiWarning ? "!" : jobs,
    status: statusWarning ? "!" : 0
  } as const;
  const managementButton = (
    <button
      aria-haspopup="dialog"
      aria-label="管理"
      aria-description={[
        downloads && `ダウンロード ${downloads}件`,
        jobs && `AI処理 ${jobs}件`,
        aiWarning && "AI機能の確認が必要です",
        statusWarning && "動作状況の確認が必要です"
      ].filter(Boolean).join("、") || undefined}
      className={isMobileLibraryViewport ? undefined : "btn management-trigger"}
      onClick={(event) => {
        opener.current = event.currentTarget;
        selectTab("download");
      }}
      title="ダウンロード、AI機能、ライブラリ管理、動作状況"
      type="button"
    >
      <svg aria-hidden="true" viewBox="0 0 24 24"><path d="M4 6h16M4 12h16M4 18h16M8 4v4m8 2v4m-6 2v4" /></svg>
      <strong>管理</strong>
      <ManagementBadge value={aiWarning || statusWarning ? "!" : downloads + jobs} />
    </button>
  );

  return (
    <main className={`app-shell ${isMobileLibraryViewport ? "mobile-home-shell" : "library-split-shell"}`}>
      <section className="hero">
        <div className="hero-brand">
          <img alt="" className="hero-logo" height="180" src="/apple-touch-icon.png" width="180" />
          <div className="hero-heading">
            <h1 className="hero-title">Web小説ビューア</h1>
            <p className="hero-version">{`${viewerBuildSummary} / ${viewerBuildCommitDate}`}</p>
          </div>
        </div>
        <div className="hero-status">
          {!isMobileLibraryViewport && managementButton}
          {fetcherUpdateNotice ? (
            <p className="hero-update-notice" role="status">
              {fetcherUpdateNotice}
            </p>
          ) : null}
          {googleBooksConfigNotice ? (
            <p className="hero-update-notice hero-config-notice" role="status">
              {googleBooksConfigNotice}
            </p>
          ) : null}
        </div>
      </section>

      {error ? <p className="message error">{error}</p> : null}

      {clientUpdateRequired ? (
        <div className="client-update-required-backdrop">
          <section
            aria-label="アプリの更新が必要です"
            aria-modal="true"
            className="overlay overlay--dialog client-update-required"
            role="alertdialog"
          >
            <div className="client-update-required-header">
              <p className="client-update-required-title">アプリの更新が必要です</p>
            </div>
            <p className="client-update-required-body">バージョンアップしました。アプリを再読み込みしてください。</p>
            <div className="reader-actions client-update-required-actions">
              <button className="btn btn--primary" onClick={() => window.location.reload()} type="button">
                再読み込み
              </button>
            </div>
          </section>
        </div>
      ) : null}

      <LibraryScreen {...libraryScreenProps} />
      {isMobileLibraryViewport && (
        <nav aria-label="トップページ" className="mobile-home-tabs">
          <button aria-current="page" className="active" onClick={onBackToLibrary} type="button">
            <svg aria-hidden="true" viewBox="0 0 24 24"><path d="M12 6Q8 3 2 4v15q6-1 10 2 4-3 10-2V4q-6-1-10 2v15" /></svg>
            <strong>ライブラリ</strong>
          </button>
          {managementButton}
        </nav>
      )}
      {active && !clientUpdateRequired && (
        <ManagementDialog
          active={active}
          indicators={indicators}
          onSelect={selectTab}
          onClose={closeManagement}
          aiGeneration={aiGeneration}
          libraryScreenProps={libraryScreenProps}
          queue={queue}
          status={status}
        />
      )}
    </main>
  );
}
