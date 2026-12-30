import {
  type FetcherTask,
  formatFetcherTask,
  formatFetcherTaskFailure,
  formatFetcherTaskStepProgress,
  getFetcherTaskTargetLabel
} from "../../features/fetcher/model";
import type { FetcherQueueResponse } from "../../features/fetcher/types";
import { FetcherRunningTasks } from "./FetcherRunningTasks";

export type FetcherTaskListEntry = {
  key: string;
  task: FetcherTask;
};

export type QueuePanelProps = {
  runningFetcherTasks: FetcherTask[];
  fetcherQueue: FetcherQueueResponse | null;
  fetcherStatusCheckedAt: string | null;
  fetcherStatusError: string | null;
  fetcherTasksFailedCount: number;
  fetcherTasksPausedCount?: number;
  fetcherTasksInterruptedCount?: number;
  fetcherUpdateNotice: string | null;
  hasFetcherStatus: boolean;
  queuedTaskPreviewEntries: FetcherTaskListEntry[];
  pausedFetcherTaskPreviewEntries?: FetcherTaskListEntry[];
  interruptedFetcherTaskPreviewEntries?: FetcherTaskListEntry[];
  queueStatusLabel: string;
  recentFailedFetcherTaskPreviewEntries: FetcherTaskListEntry[];
};

export type QueuePanelComponentProps = {
  formatDate: (value: string | null) => string;
  queue: QueuePanelProps;
  onScrollToQueueProgress: () => void;
};

export function QueuePanel({ formatDate, onScrollToQueueProgress, queue }: QueuePanelComponentProps) {
  const {
    runningFetcherTasks,
    fetcherQueue,
    fetcherStatusCheckedAt,
    fetcherStatusError,
    fetcherTasksFailedCount,
    fetcherTasksPausedCount = 0,
    fetcherTasksInterruptedCount = 0,
    hasFetcherStatus,
    queuedTaskPreviewEntries,
    pausedFetcherTaskPreviewEntries = [],
    interruptedFetcherTaskPreviewEntries = [],
    queueStatusLabel,
    recentFailedFetcherTaskPreviewEntries
  } = queue;

  return (
    <section aria-label="取得状況詳細" className="mobile-status-section">
      <header className="queue-card-header">
        <div>
          <strong>取得状況</strong>
          <small>{queueStatusLabel}</small>
        </div>
        <span>{fetcherStatusCheckedAt ? formatDate(fetcherStatusCheckedAt) : "確認中"}</span>
      </header>
      <div className="queue-card-metrics">
        <span className={`queue-chip ${fetcherQueue?.running ? "active" : ""}`}>
          実行中: {fetcherQueue?.running ? "yes" : "no"}
        </span>
        <span className="queue-chip">待機: {fetcherQueue?.queued ?? fetcherQueue?.total ?? 0}</span>
        <span className="queue-chip">一時停止: {fetcherQueue?.paused ?? 0}</span>
        <span className="queue-chip">中断: {fetcherQueue?.interrupted ?? 0}</span>
        <span className="queue-chip">worker: {fetcherQueue?.worker ?? 0}</span>
        <span className="queue-chip">web: {fetcherQueue?.webWorker ?? 0}</span>
      </div>
      {fetcherStatusError ? <p className="queue-card-message">{fetcherStatusError}</p> : null}
      {hasFetcherStatus ? (
        <div className="queue-card-body">
          <FetcherRunningTasks tasks={runningFetcherTasks} />
          <div className="queue-card-block">
            <strong>待機列</strong>
            {queuedTaskPreviewEntries.length > 0 ? (
              <ul className="queue-task-list">
                {queuedTaskPreviewEntries.map((entry) => (
                  <li key={entry.key}>
                    {formatFetcherTask(entry.task)}
                    {formatFetcherTaskStepProgress(entry.task) ? ` (${formatFetcherTaskStepProgress(entry.task)})` : ""}
                  </li>
                ))}
              </ul>
            ) : (
              <p>待機中のタスクはありません。</p>
            )}
          </div>
          <div className="queue-card-block">
            <strong>一時停止・中断</strong>
            <p>
              一時停止: {fetcherTasksPausedCount} 件 / 中断: {fetcherTasksInterruptedCount} 件
            </p>
            {pausedFetcherTaskPreviewEntries.length > 0 || interruptedFetcherTaskPreviewEntries.length > 0 ? (
              <ul className="queue-task-list">
                {pausedFetcherTaskPreviewEntries.map((entry) => (
                  <li key={entry.key}>{formatFetcherTask(entry.task)}</li>
                ))}
                {interruptedFetcherTaskPreviewEntries.map((entry) => (
                  <li key={entry.key}>{formatFetcherTask(entry.task)}</li>
                ))}
              </ul>
            ) : (
              <p>再開できるタスクはありません。</p>
            )}
          </div>
          <div className="queue-card-block compact">
            <strong>直近失敗・中止</strong>
            <p>{fetcherTasksFailedCount} 件</p>
            {recentFailedFetcherTaskPreviewEntries.length > 0 ? (
              <ul className="queue-task-list">
                {recentFailedFetcherTaskPreviewEntries.map((entry) => (
                  <li key={entry.key}>
                    {getFetcherTaskTargetLabel(entry.task) ?? "対象未取得"}: {formatFetcherTaskFailure(entry.task)}
                    {formatFetcherTaskStepProgress(entry.task) ? ` (${formatFetcherTaskStepProgress(entry.task)})` : ""}
                  </li>
                ))}
              </ul>
            ) : (
              <p>失敗履歴はありません。</p>
            )}
          </div>
        </div>
      ) : null}
      <button className="btn btn--tonal queue-detail-button" onClick={onScrollToQueueProgress} type="button">
        ダウンロードで進捗を見る
      </button>
    </section>
  );
}
