import { StatusTag } from "../../shared/ui";
import { formatExtractionJobStage } from "../extraction/jobStage";
import { formatDate } from "../../shared/date";
import { getAiGenerationModeLabel, getCharacterGenerationStrategyLabel, type AiGenerationJobFilter } from "./model";
import { ExtractionJobTiming, formatExtractionTimingTarget } from "./ExtractionJobTiming";
import type { AiGenerationJobSummary } from "./types";

export type AiJobsViewProps = {
  aiGenerationJobsError: string | null;
  isAiGenerationJobsLoading: boolean;
  hasAiGenerationJobs: boolean;
  aiGenerationJobFilter: AiGenerationJobFilter;
  onSetAiGenerationJobFilter: (filter: AiGenerationJobFilter) => void;
  aiGenerationActiveJobsCount: number;
  aiGenerationFailedJobsCount: number;
  aiGenerationCompletedJobsCount: number;
  visibleAiGenerationJobs: AiGenerationJobSummary[];
  onOpenNovelFromJob: (novelId: string) => void;
  controllingJobId: string | null;
  onControlJob: (novelId: string, jobId: string, action: "pause" | "resume" | "cancel") => void | Promise<void>;
};

export function AiJobsView({
  aiGenerationJobsError,
  isAiGenerationJobsLoading,
  hasAiGenerationJobs,
  aiGenerationJobFilter,
  onSetAiGenerationJobFilter,
  aiGenerationActiveJobsCount,
  aiGenerationFailedJobsCount,
  aiGenerationCompletedJobsCount,
  visibleAiGenerationJobs,
  onOpenNovelFromJob,
  controllingJobId,
  onControlJob
}: AiJobsViewProps) {
  const filters = [
    { value: "active", label: "進行中", count: aiGenerationActiveJobsCount },
    { value: "failed", label: "失敗", count: aiGenerationFailedJobsCount },
    { value: "completed", label: "完了", count: aiGenerationCompletedJobsCount }
  ] as const;

  return <div className="ai-workspace-body">
          {aiGenerationJobsError ? <p className="message error">{aiGenerationJobsError}</p> : null}
          {isAiGenerationJobsLoading && !hasAiGenerationJobs ? <p className="message">AI処理の履歴を読み込み中...</p> : null}
          <div className="panel-header compact">
            <div>
              <h3>AI処理の履歴</h3>
              <p>人物・用語の抽出、地図、挿絵などの処理状況と失敗を確認します。挿絵は画像生成の最近の実行結果のみ表示します。</p>
            </div>
          </div>
          <fieldset className="ai-job-filters">
            <legend>状態で絞り込み</legend>
            <div className="ai-job-filter-options">
              {filters.map(({ value, label, count }) => (
                <button
                  aria-pressed={aiGenerationJobFilter === value}
                  className="filter-chip ai-job-filter"
                  key={value}
                  onClick={() => onSetAiGenerationJobFilter(value)}
                  type="button"
                >
                  {label} <span className="ai-job-filter-count">{count}</span>
                </button>
              ))}
            </div>
          </fieldset>
          {visibleAiGenerationJobs.length > 0 ? (
            <div className="scroll-area ai-job-list ai-job-list-limited">
              {visibleAiGenerationJobs.map((job) => (
                <article className="library-queue-card ai-job-card" key={`${job.kind ?? "extraction"}:${job.novelId}:${job.jobId}`}>
                  <div className="library-queue-card-heading">
                    <div className="library-queue-card-copy">
                      <strong>{job.novelTitle ?? job.novelId}</strong>
                      <p>
                        {job.kind === "world_map" ? "地図" : job.kind === "illustration" ? "AI挿絵" : "人物・用語の抽出"} /{" "}
                        {job.profileLabel ? `${job.profileLabel} / ` : ""}
                        {job.kind === "illustration"
                          ? (job.targetEpisodeNumber ? `第${job.targetEpisodeNumber}話` : "対象話不明")
                          : isExtractionJob(job)
                            ? (formatExtractionTimingTarget(job) ?? "対象範囲不明")
                            : formatAiGenerationJobTarget(job.targetEpisodeNumber ? String(job.targetEpisodeNumber) : job.requestedUpToEpisodeIndex)}
                        {isExtractionJob(job) ? ` / ${getAiGenerationModeLabel(job.generationMode)} / ${formatAiGenerationJobStrategy(job)}` : ""}
                        {job.modelId ? ` / ${job.modelId}` : ""}
                      </p>
                    </div>
                    <div className="library-queue-card-badges">
                      <StatusTag status={job.status}>
                        {formatAiGenerationJobStatus(job)}
                      </StatusTag>
                    </div>
                  </div>
                  <div className="library-queue-card-meta">
                    <span>受付: {formatDate(job.createdAt)}</span>
                    {job.startedAt ? <span>開始: {formatDate(job.startedAt)}</span> : null}
                    {job.finishedAt ? <span>終了: {formatDate(job.finishedAt)}</span> : null}
                  </div>
                  {isExtractionJob(job) ? <ExtractionJobTiming job={job} /> : null}
                  {job.errorMessage ? <p className="message error">{job.errorMessage}</p> : null}
                  <div className="panel-header-actions">
                    <button className="btn btn--tonal" onClick={() => onOpenNovelFromJob(job.novelId)} type="button">
                      作品を開く
                    </button>
                    {isExtractionJob(job) && (job.status === "queued" || job.status === "running") ? (
                      <button className="btn" disabled={controllingJobId === job.jobId} onClick={() => void onControlJob(job.novelId, job.jobId, "pause")} type="button">
                        一時停止
                      </button>
                    ) : null}
                    {isExtractionJob(job) && (job.status === "paused" || job.status === "interrupted") ? (
                      <button className="btn" disabled={controllingJobId === job.jobId} onClick={() => void onControlJob(job.novelId, job.jobId, "resume")} type="button">
                        再開
                      </button>
                    ) : null}
                    {isExtractionJob(job) && ["queued", "running", "pausing", "paused", "interrupted"].includes(job.status) ? (
                      <button className="btn btn--danger" disabled={controllingJobId === job.jobId} onClick={() => void onControlJob(job.novelId, job.jobId, "cancel")} type="button">
                        中止
                      </button>
                    ) : null}
                  </div>
                </article>
              ))}
            </div>
          ) : (
            <p className="message">
              {aiGenerationJobFilter === "active"
                ? "進行中のAI処理はありません。"
                : aiGenerationJobFilter === "failed"
                  ? "失敗したAI処理はありません。"
                  : "完了済みのAI処理はまだありません。"}
            </p>
          )}

  </div>;
}

function isExtractionJob(job: AiGenerationJobSummary) {
  return job.kind === undefined || job.kind === "extraction";
}

function formatAiGenerationJobStatus(job: AiGenerationJobSummary): string {
  if (job.kind === "world_map") {
    switch (job.progressStage) {
      case "spec_running": return "地理情報を生成中";
      case "prompt_running": return "プロンプトを生成中";
      case "images_running": return "画像を生成中";
      case "prompt_ready": return "プロンプト作成済み";
      case "ready": return "地図画像作成済み";
      case "interrupted": return "中断";
    }
  }
  return formatExtractionJobStage(isExtractionJob(job) ? job : { status: job.status });
}

function formatAiGenerationJobTarget(episodeIndex: string): string {
  return /^\d+$/.test(episodeIndex) ? `第${episodeIndex}話まで` : "対象範囲不明";
}

function formatAiGenerationJobStrategy(job: AiGenerationJobSummary): string {
  if (job.status === "incompatible" && !job.generationStrategy) {
    return "生成方式不明";
  }
  return getCharacterGenerationStrategyLabel(job.generationStrategy);
}
