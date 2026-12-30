import { LibraryListHeader, type LibraryControls } from "./features/library/LibraryListHeader";
import { StatusTag, progressTone } from "./shared/ui";
import { SavedNovelUpdates } from "./features/library/SavedNovelUpdates";
import { CoverRefresh } from "./features/publications/CoverRefresh";
import { EpubImport } from "./features/library/EpubImport";
import { useRef, type ChangeEvent, type DragEvent, type FormEvent } from "react";
import {
  formatFetcherTaskProgress,
  formatFetcherTaskStepProgress,
  formatFetcherTaskFailure,
  getFetcherTaskProgressValue,
  getFetcherTaskStatusLabel,
  getFetcherTaskTargetLabel,
  getFetcherTaskTypeLabel,
  hasFetcherTaskDeterminateProgress,
  type FetcherTask
} from "./features/fetcher/model";
import { formatNovelLastReadLabel } from "./features/library/bookmarkSummary";
import { formatDate } from "./shared/date";
import { ListPaginationControls } from "./ListPaginationControls";
import { StorageUsagePopover } from "./StorageUsagePopover";
import type { NovelSummary } from "./features/library/types";

type Pagination = {
  currentPage: number;
  endItemNumber: number;
  startItemNumber: number;
  totalItems: number;
  totalPages: number;
};

type ActiveTaskEntry = {
  key: string;
  task: FetcherTask;
};

function formatFetchStatusLabel(novel: NovelSummary): string {
  switch (novel.fetchStatus) {
    case "partial":
      return "取得中";
    case "failed":
      return "失敗";
    case "canceled":
      return "中止";
    default:
      return novel.fetchStatus ?? "取得状態";
  }
}

function formatFetchStatusDetail(novel: NovelSummary): string {
  const savedEpisodes = novel.savedEpisodes ?? 0;
  const base = `${savedEpisodes} / ${novel.totalEpisodes} 話を保存済み`;
  if (novel.resumeEpisodeId) {
    return `${base}、${novel.resumeEpisodeId} 話から再開できます。`;
  }
  if (novel.failedEpisodeId) {
    return `${base}、${novel.failedEpisodeId} 話で停止しました。`;
  }
  return base;
}

function canResumeNovel(novel: NovelSummary): boolean {
  const hasIncompleteFetchStatus = Boolean(novel.fetchStatus && novel.fetchStatus !== "complete");
  const hasUnsavedEpisodes = typeof novel.savedEpisodes === "number" && novel.savedEpisodes < novel.totalEpisodes;

  return Boolean(novel.fetcherWorkId && (novel.resumeEpisodeId || hasIncompleteFetchStatus || hasUnsavedEpisodes));
}

function isGoogleBooksCover(novel: NovelSummary): novel is NovelSummary & { publicationCoverSourceUrl: string } {
  return novel.publicationCoverSource === "Google Books" && Boolean(novel.publicationCoverSourceUrl);
}

function formatPublicationKindLabel(kind: NovelSummary["publicationCoverKind"]): string {
  switch (kind) {
    case "novel":
      return "小説版";
    case "comic":
      return "コミック版";
    default:
      return "書籍";
  }
}

type Props = {
  novelsCount: number;
  filteredNovelsCount: number;
  libraryControls: LibraryControls;
  libraryFilterQuery: string;
  section?: "download" | "management";
  isDownloadDropActive: boolean;
  downloadTarget: string;
  downloadForce: boolean;
  isDownloadSubmitting: boolean;
  isLibraryExporting?: boolean;
  isLibraryImporting?: boolean;
  libraryNotice: string | null;
  activeFetcherTasksCount: number;
  activeFetcherTaskEntries: ActiveTaskEntry[];
  fetcherTaskEntries?: ActiveTaskEntry[];
  fetcherStatusError: string | null;
  fetcherQueueRunning: boolean;
  queueStatusLabel: string;
  fetcherStatusCheckedAt: string | null;
  cancelingFetcherTaskIds: Set<string>;
  controllingFetcherTaskIds?: Set<string>;
  resumingNovelIds: Set<string>;
  updatingNovelIds?: Set<string>;
  libraryPagination: Pagination;
  resumableNovels?: NovelSummary[];
  updatableNovels?: NovelSummary[];
  visibleLibraryNovels: NovelSummary[];
  selectedNovelId: string | null;
  openingReaderId?: string | null;
  onDownloadTargetChange: (value: string) => void;
  onDownloadForceChange: (checked: boolean) => void;
  onCoversUpdated?: () => void;
  onEpubImported?: (count: number) => void;
  onDownloadSubmit: (event: FormEvent<HTMLFormElement>) => void | Promise<void>;
  onExportLibrary?: () => void | Promise<void>;
  onImportLibrary?: (file: File) => void | Promise<void>;
  onDownloadDragEnter: (event: DragEvent<HTMLDivElement>) => void;
  onDownloadDragLeave: (event: DragEvent<HTMLDivElement>) => void;
  onDownloadDragOver: (event: DragEvent<HTMLDivElement>) => void;
  onDownloadDrop: (event: DragEvent<HTMLDivElement>) => void;
  onCancelFetcherTask: (taskId: string) => void | Promise<void>;
  onPauseFetcherTask?: (taskId: string) => void | Promise<void>;
  onResumeFetcherTask?: (taskId: string) => void | Promise<void>;
  onLibraryFilterQueryChange: (value: string) => void;
  onClearLibraryFilter: () => void;
  onLibraryPageChange: (page: number) => void;
  onOpenLastRead: (novelId: string) => void;
  onOpenNovelToc?: (novelId: string) => void;
  onSelectNovel: (novelId: string) => void;
  onResumeNovel: (novelId: string) => void | Promise<void>;
  onUpdateNovels: (novelIds: string[]) => Promise<boolean>;
};

export function LibraryPanel({
  novelsCount,
  filteredNovelsCount,
  libraryControls,
  libraryFilterQuery,
  section,
  isDownloadDropActive,
  downloadTarget,
  downloadForce,
  isDownloadSubmitting,
  isLibraryExporting = false,
  isLibraryImporting = false,
  libraryNotice,
  activeFetcherTasksCount,
  activeFetcherTaskEntries,
  fetcherTaskEntries = activeFetcherTaskEntries,
  fetcherStatusError,
  fetcherQueueRunning,
  queueStatusLabel,
  fetcherStatusCheckedAt,
  cancelingFetcherTaskIds = new Set<string>(),
  controllingFetcherTaskIds = cancelingFetcherTaskIds,
  resumingNovelIds = new Set<string>(),
  updatingNovelIds = new Set<string>(),
  libraryPagination,
  resumableNovels = [],
  updatableNovels = [],
  visibleLibraryNovels,
  selectedNovelId,
  openingReaderId,
  onDownloadTargetChange,
  onDownloadForceChange,
  onCoversUpdated,
  onEpubImported,
  onDownloadSubmit,
  onExportLibrary = () => {},
  onImportLibrary = () => {},
  onDownloadDragEnter,
  onDownloadDragLeave,
  onDownloadDragOver,
  onDownloadDrop,
  onCancelFetcherTask = () => {},
  onPauseFetcherTask = () => {},
  onResumeFetcherTask = () => {},
  onLibraryFilterQueryChange,
  onClearLibraryFilter,
  onLibraryPageChange,
  onOpenLastRead,
  onOpenNovelToc,
  onSelectNovel,
  onResumeNovel,
  onUpdateNovels
}: Props) {
  const importInputRef = useRef<HTMLInputElement>(null);
  const libraryPagerTopRef = useRef<HTMLElement>(null);
  const libraryPagerProps = {
    ...libraryPagination,
    label: "ライブラリ一覧",
    onPageChange: onLibraryPageChange
  };

  function handleImportFileChange(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (file) {
      void onImportLibrary(file);
    }
  }
  const showCoverColumn = visibleLibraryNovels.some((novel) => novel.publicationCoverImageUrl);
  const googleBooksCoverNovels = visibleLibraryNovels.filter(isGoogleBooksCover);
  const googleBooksCoverCredit =
    googleBooksCoverNovels.length > 0 ? (
      <details className="library-provider-credit">
        <summary>
          <span aria-hidden="true" className="library-provider-credit-icon">
            i
          </span>
          <span className="library-provider-credit-label">カバー出典</span>
          <span className="library-provider-credit-powered">Powered by Google</span>
        </summary>
        <ul>
          {googleBooksCoverNovels.map((novel) => (
            <li key={`${novel.novelId}-${novel.publicationCoverKind ?? "book"}`}>
              <span>
                {novel.displayTitle || novel.title}（{formatPublicationKindLabel(novel.publicationCoverKind)}）
              </span>
              <a href={novel.publicationCoverSourceUrl} rel="noreferrer" target="_blank">
                Google Books で見る
              </a>
            </li>
          ))}
        </ul>
      </details>
    ) : null;

  if (section === "management") {
    return (
      <div className="library-maintenance">
        {libraryNotice && <p role="status" className="message">{libraryNotice}</p>}
        <section className="library-maintenance-section">
          <h3>ライブラリの移行</h3>
          <p>作品の一覧と既読位置、栞を YAML でやりとりします。本文や作品メモは含みません。</p>
          <div className="library-maintenance-actions">
            <button
              aria-label="ライブラリを書き出す"
              className="btn"
              disabled={isLibraryExporting || novelsCount === 0}
              onClick={() => void onExportLibrary()}
              type="button"
            >
              {isLibraryExporting ? "出力中..." : "書き出す"}
            </button>
            <button
              aria-label="ライブラリを読み込む"
              className="btn"
              disabled={isLibraryImporting}
              onClick={() => importInputRef.current?.click()}
              type="button"
            >
              {isLibraryImporting ? "読込中..." : "読み込む"}
            </button>
            <input
              accept=".yaml,.yml,application/x-yaml,text/yaml"
              aria-label="読み込むライブラリファイルを選択"
              hidden
              onChange={handleImportFileChange}
              ref={importInputRef}
              type="file"
            />
          </div>
        </section>
        <section className="library-maintenance-section">
          <h3>表紙</h3>
          <p>登録済みの ISBN から、手動登録と非表示を除く表紙を更新します。</p>
          <div className="library-maintenance-actions"><CoverRefresh onUpdated={onCoversUpdated} /></div>
        </section>
        <StorageUsagePopover selectedNovelId={selectedNovelId} />
      </div>
    );
  }

  if (section === "download") {
    return (
      <div className="library-maintenance">
        {libraryNotice && <p role="status" className="message">{libraryNotice}</p>}
        <section className="library-maintenance-section">
          <h3>作品を追加</h3>
          <div
            className={`library-download-composer ${isDownloadDropActive ? "drag-active" : ""}`}
            onDragEnterCapture={onDownloadDragEnter}
            onDragLeaveCapture={onDownloadDragLeave}
            onDragOverCapture={onDownloadDragOver}
            onDropCapture={onDownloadDrop}
          >
            <form className="download-form" onSubmit={(event) => void onDownloadSubmit(event)}>
              <label className="download-form-field">
                <span>対象</span>
                <input
                  onChange={(event) => onDownloadTargetChange(event.target.value)}
                  placeholder="Nコードまたは作品URL（ドロップ可）"
                  type="text"
                  value={downloadTarget}
                />
              </label>
              <div className="download-form-options">
                <label className="download-form-checkbox">
                  <input checked={downloadForce} onChange={(event) => onDownloadForceChange(event.target.checked)} type="checkbox" />
                  <span>既存分も再取得</span>
                </label>
              </div>
              <div className="download-form-actions">
                <button className="btn btn--primary" disabled={isDownloadSubmitting || downloadTarget.trim().length === 0} type="submit">
                  {isDownloadSubmitting ? "開始中..." : "ダウンロード"}
                </button>
              </div>
            </form>
            <EpubImport onImported={onEpubImported} />
          </div>
        </section>
        <SavedNovelUpdates novels={updatableNovels} busyIds={updatingNovelIds} onUpdate={onUpdateNovels} />
        <section className="library-maintenance-section">
          <div className="panel-header compact">
            <div>
              <h3>再開待ち</h3>
              <p>{resumableNovels.length > 0 ? `${resumableNovels.length} 作品` : "中断中の作品はありません"}</p>
            </div>
          </div>
          {resumableNovels.length > 0 ? (
            <div className="library-maintenance-list">
              {resumableNovels.map((novel) => (
                <article className="library-maintenance-row" key={novel.novelId}>
                  <div>
                    <strong>{novel.displayTitle || novel.title}</strong>
                    <span>{formatFetchStatusDetail(novel)}</span>
                  </div>
                  <button
                    className="btn"
                    disabled={resumingNovelIds.has(novel.novelId) || !canResumeNovel(novel)}
                    onClick={() => void onResumeNovel(novel.novelId)}
                    type="button"
                  >
                    {resumingNovelIds.has(novel.novelId) ? "再開中..." : "再開"}
                  </button>
                </article>
              ))}
            </div>
          ) : (
            <p className="message">失敗や中断がある作品は、ここからすぐ再開できます。</p>
          )}
        </section>
        <section className="library-queue-section" id="library-queue-progress">
          <div className="panel-header compact library-queue-header">
            <div>
              <h3>ダウンロード進捗</h3>
              <p>
                {fetcherStatusError
                  ? fetcherStatusError
                  : fetcherTaskEntries.length > 0
                    ? activeFetcherTasksCount > 0
                      ? `${activeFetcherTasksCount} 件のタスクを監視中`
                      : `${fetcherTaskEntries.length} 件の再開可能タスクがあります`
                    : "待機中のタスクはありません。"}
              </p>
            </div>
            <div className="library-queue-header-meta">
              <span className={`queue-chip ${fetcherQueueRunning ? "active" : ""}`}>{queueStatusLabel}</span>
              <span>{fetcherStatusCheckedAt ? formatDate(fetcherStatusCheckedAt) : "確認中"}</span>
            </div>
          </div>
          {fetcherTaskEntries.length > 0 ? (
            <div className="library-queue-list">
              {fetcherTaskEntries.map(({ key, task }) => (
                <article className="library-queue-card" key={key}>
                  <div className="library-queue-card-heading">
                    <div className="library-queue-card-copy">
                      <strong>{getFetcherTaskTargetLabel(task) ?? "対象未取得"}</strong>
                      <p>{task.novelAuthor ?? task.message ?? "メッセージなし"}</p>
                    </div>
                    <div className="library-queue-card-badges">
                      <span className="tag">{getFetcherTaskTypeLabel(task.type)}</span>
                      <StatusTag status={task.status}>{getFetcherTaskStatusLabel(task.status)}</StatusTag>
                      {task.canPause ? (
                        <button
                          aria-label={`${getFetcherTaskTargetLabel(task) ?? "タスク"}を一時停止`}
                          className="btn queue-task-action-button pause"
                          disabled={controllingFetcherTaskIds.has(task.id)}
                          onClick={() => void onPauseFetcherTask(task.id)}
                          type="button"
                        >
                          {controllingFetcherTaskIds.has(task.id) ? "一時停止中..." : "一時停止"}
                        </button>
                      ) : null}
                      {task.canResume ? (
                        <button
                          aria-label={`${getFetcherTaskTargetLabel(task) ?? "タスク"}${task.status === "failed" ? "を再試行" : "を再開"}`}
                          className="btn queue-task-action-button resume"
                          disabled={controllingFetcherTaskIds.has(task.id)}
                          onClick={() => void onResumeFetcherTask(task.id)}
                          type="button"
                        >
                          {controllingFetcherTaskIds.has(task.id)
                            ? task.status === "failed"
                              ? "再試行中..."
                              : "再開中..."
                            : task.status === "failed"
                              ? "再試行"
                              : "再開"}
                        </button>
                      ) : null}
                      {task.canCancel ? (
                        <button
                          aria-label={`${getFetcherTaskTargetLabel(task) ?? "タスク"}${task.status === "failed" ? "を破棄" : "を中止"}`}
                          className="btn btn--danger queue-task-cancel-button"
                          disabled={controllingFetcherTaskIds.has(task.id)}
                          onClick={() => void onCancelFetcherTask(task.id)}
                          type="button"
                        >
                          {cancelingFetcherTaskIds.has(task.id)
                            ? task.status === "failed"
                              ? "破棄中..."
                              : "中止中..."
                            : task.status === "failed"
                              ? "破棄"
                              : "中止"}
                        </button>
                      ) : null}
                    </div>
                  </div>
                  <div className="library-queue-progress">
                    <div className="library-queue-progress-copy">
                      <strong>{formatFetcherTaskProgress(task)}</strong>
                      <span>{formatFetcherTaskStepProgress(task) ?? "話数進捗は未取得"}</span>
                    </div>
                    <div
                      aria-hidden="true"
                      data-tone={progressTone(task.status)}
                      className={`progress ${hasFetcherTaskDeterminateProgress(task) ? "" : "indeterminate"}`}
                    >
                      <span style={{ width: `${getFetcherTaskProgressValue(task)}%` }} />
                    </div>
                  </div>
                  <div className="library-queue-card-meta">
                    {task.novelId ? <span>ID: {task.novelId}</span> : null}
                    {task.target && task.target !== task.novelId ? <span>対象: {task.target}</span> : null}
                    {task.message ? <span>{task.message}</span> : null}
                    {task.errorMessage ? <span>理由: {formatFetcherTaskFailure(task)}</span> : null}
                    <span>受付: {formatDate(task.createdAt)}</span>
                    {task.startedAt ? <span>開始: {formatDate(task.startedAt)}</span> : null}
                  </div>
                </article>
              ))}
            </div>
          ) : (
            <p className="message">現在表示できる進行中タスクはありません。</p>
          )}
        </section>
      </div>
    );
  }

  return (
    <section className="panel library-panel">
      <LibraryListHeader
        {...libraryControls}
        total={novelsCount}
        count={filteredNovelsCount}
        query={libraryFilterQuery}
        onQueryChange={onLibraryFilterQueryChange}
        onClear={onClearLibraryFilter}
      />
      {libraryNotice ? <p className="message">{libraryNotice}</p> : null}
      {libraryPagination.totalPages > 1 && <ListPaginationControls {...libraryPagerProps} navRef={libraryPagerTopRef} />}
      <div className="library-list">
        {filteredNovelsCount === 0 ? (
          <div className="library-empty-card">
            <strong>{novelsCount === 0 ? "まだ作品がありません" : "条件に一致する作品がありません"}</strong>
            <p>
              {novelsCount === 0
                ? "「管理」→「ダウンロード」から Nコードや作品 URL を追加できます。"
                : "絞り込み条件を変えると、別の作品も表示できます。"}
            </p>
          </div>
        ) : (
          visibleLibraryNovels.map((novel) => {
            const hasGoogleBooksCover = isGoogleBooksCover(novel);
            const lastReadLabel = novel.lastReadEpisodeIndex ? `既読: ${formatNovelLastReadLabel(novel)}` : "未読";
            const cardTextContents = (
              <>
                <span className="library-card-title-row">
                  <strong>{novel.displayTitle || novel.title}</strong>
                  <span className="library-site">{novel.siteName}</span>
                </span>
                <span className="library-card-author">{novel.author || "著者未設定"}</span>
                <span className="library-card-chip reading" title={lastReadLabel}>
                  {lastReadLabel}
                </span>
                <span className="library-card-meta">
                  <span className="library-card-chip compact episodes">話数: {novel.totalEpisodes}</span>
                  {novel.fetchStatus && novel.fetchStatus !== "complete" ? (
                    <StatusTag status={novel.fetchStatus}>{formatFetchStatusLabel(novel)}</StatusTag>
                  ) : null}
                  <span className="library-card-chip compact bookmarks">栞: {novel.bookmarkCount}</span>
                </span>
                <span className="library-card-updated">
                  {libraryControls.options.sort.startsWith("read-") && novel.lastReadEpisodeIndex !== null
                    ? `最終既読: ${formatDate(novel.lastReadAt ?? null)}`
                    : `更新: ${formatDate(novel.updatedAt)}`}
                </span>
                {novel.fetchStatus && novel.fetchStatus !== "complete" ? (
                  <span className="library-fetch-status">
                    {formatFetchStatusDetail(novel)}
                  </span>
                ) : null}
              </>
            );
            const cardContents = (
              <>
                {showCoverColumn ? (
                  <span className="library-card-cover" aria-hidden="true">
                    {novel.publicationCoverImageUrl ? (
                      <img alt="" src={novel.publicationCoverImageUrl} />
                    ) : (
                      <svg aria-hidden="true" viewBox="0 0 24 24" focusable="false">
                        <path d="M12 6Q8 3 2 4v15q6-1 10 2 4-3 10-2V4q-6-1-10 2v15" />
                      </svg>
                    )}
                  </span>
                ) : null}
                <span className="library-card-main">{cardTextContents}</span>
              </>
            );
            const coverSourceLink = hasGoogleBooksCover ? (
              <a
                aria-label={`${novel.displayTitle || novel.title} ${formatPublicationKindLabel(novel.publicationCoverKind)}を Google Books で見る`}
                className="library-card-cover-source-link"
                href={novel.publicationCoverSourceUrl}
                onClick={(event) => event.stopPropagation()}
                rel="noreferrer"
                target="_blank"
                title="Google Books で見る"
              >
                ⧉
              </a>
            ) : null;
            return (
              <article
                key={novel.novelId}
                className={`library-card ${showCoverColumn ? "has-cover" : ""} ${novel.novelId === selectedNovelId ? "selected" : ""}`}
                data-novel-id={novel.novelId}
              >
                <button
                  aria-expanded={onOpenNovelToc ? undefined : novel.novelId === selectedNovelId}
                  className={`library-card-primary-button ${showCoverColumn ? "has-cover" : ""}`}
                  onClick={() => onSelectNovel(novel.novelId)}
                  type="button"
                >
                  {cardContents}
                </button>
                {coverSourceLink}
                {onOpenNovelToc ? (
                  <button
                    aria-label={`${novel.displayTitle || novel.title} の目次を開く`}
                    className="btn library-card-toc-button"
                    onClick={() => onOpenNovelToc(novel.novelId)}
                    type="button"
                  >
                    目次
                  </button>
                ) : (
                  <button
                    className="btn library-card-read-button"
                    disabled={openingReaderId === novel.novelId}
                    onClick={() => onOpenLastRead(novel.novelId)}
                    type="button"
                  >
                    {openingReaderId === novel.novelId ? "読み込み中" : novel.lastReadEpisodeIndex ? "続きを読む" : "読み始める"}
                  </button>
                )}
              </article>
            );
          })
        )}
      </div>
      {libraryPagination.totalPages > 1 ? (
        <ListPaginationControls
          {...libraryPagerProps}
          ariaLabel="ライブラリ一覧ページ切り替え（下部）"
          returnFocusTo={libraryPagerTopRef}
        />
      ) : null}
      {googleBooksCoverCredit}
    </section>
  );
}
