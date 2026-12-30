import { QueuePanel, type QueuePanelProps } from "./QueuePanel";
import { StatusTag } from "../../shared/ui";
import type { ApiClientUpdateRequiredEventDetail } from "../../api/contract";
import type { RuntimeStatusResponse } from "../../features/runtime/types";

export type LibraryStatusPanelProps = {
  clientUpdateRequired: ApiClientUpdateRequiredEventDetail | null;
  error: string | null;
  formatDate: (value: string | null) => string;
  googleBooksConfigNotice: string | null;
  runtimeStatus: RuntimeStatusResponse | null;
  runtimeStatusLabel: string;
  viewerBuildCommitDate: string;
  viewerBuildSummary: string;
};

type StatusPanelProps = {
  queue: QueuePanelProps;
  status: LibraryStatusPanelProps;
  onScrollToQueueProgress: () => void;
};

export function StatusPanel({ queue, status, onScrollToQueueProgress }: StatusPanelProps) {
  const { formatDate, runtimeStatus, runtimeStatusLabel } = status;
  const { fetcherUpdateNotice } = queue;

  return (
    <section className="mobile-status-panel">
      <div className="panel-header">
        <div>
          <h2>動作状況</h2>
          <p>{runtimeStatusLabel}</p>
        </div>
      </div>
      {fetcherUpdateNotice ? (
        <p className="hero-update-notice mobile-status-update" role="status">
          {fetcherUpdateNotice}
        </p>
      ) : null}
      <div className="mobile-status-section">
        <div className="mobile-status-section-header">
          <strong>サービスの状態</strong>
          <span>{runtimeStatus ? formatDate(runtimeStatus.checkedAt) : "確認中"}</span>
        </div>
        <div className="status-popover-list mobile-status-list">
          {(runtimeStatus?.services ?? []).map((service) => (
            <article className="status-item" key={service.id}>
              <div className="status-item-heading">
                <strong>{service.label}</strong>
                <StatusTag status={service.status}>{service.summary}</StatusTag>
              </div>
              <p>{service.detail}</p>
            </article>
          ))}
          {!runtimeStatus ? <p className="message">動作状況を確認中...</p> : null}
        </div>
      </div>
      <QueuePanel formatDate={formatDate} queue={queue} onScrollToQueueProgress={onScrollToQueueProgress} />
    </section>
  );
}
