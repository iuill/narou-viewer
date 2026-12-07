import { Fragment } from "react";
import type { AiGenerationJobSummary } from "./types";

const TIMING_STAGES = [
  ["setup", "生成前の確認・再開の準備"],
  ["loadingEpisodes", "本文の読み込み"],
  ["planningBatches", "本文のまとまりを準備"],
  ["discovery", "人物候補の探索"],
  ["extraction", "人物・用語の抽出"],
  ["integration", "名寄せ・統合・補正"],
  ["finalizing", "保存・後処理"]
] as const;

type TimingTarget = Partial<Pick<AiGenerationJobSummary, "targetEpisodeNumber" | "requestedUpToEpisodeIndex">>;
type TimingJob = Pick<AiGenerationJobSummary, "status" | "stageDurationsMs"> &
  TimingTarget & Partial<Pick<AiGenerationJobSummary, "loadedEpisodeCount" | "batchCount" | "completedBatchCount">>;

export function formatExtractionTimingTarget(job: TimingTarget): string | null {
  if (typeof job.targetEpisodeNumber === "number" && job.targetEpisodeNumber > 0) {
    return `第${formatCount(job.targetEpisodeNumber)}話まで`;
  }
  return job.requestedUpToEpisodeIndex ? `対象話ID ${job.requestedUpToEpisodeIndex}` : null;
}

export function ExtractionJobTiming({ job }: { job: TimingJob }) {
  const inProgress = job.status === "running" || job.status === "pausing";
  if ((!inProgress && job.status !== "completed" && job.status !== "failed") || !job.stageDurationsMs) {
    return null;
  }
  const durations = job.stageDurationsMs;
  const rows = TIMING_STAGES.flatMap(([stage, label]) => {
    const ms = durations[stage];
    return Number.isFinite(ms) && ms > 0 ? [{ stage, label, ms }] : [];
  });
  const targetWaitMs = durations.targetWait;
  const hasTargetWait = Number.isFinite(targetWaitMs) && targetWaitMs > 0;
  if (rows.length === 0 && !hasTargetWait) {
    return null;
  }
  const total = rows.reduce((sum, row) => sum + row.ms, 0);
  const longest = Math.max(0, ...rows.map((row) => row.ms));
  const target = formatExtractionTimingTarget(job);
  const context = [
    target ? (job.targetEpisodeNumber ? `対象 ${target}` : target) : null,
    typeof job.loadedEpisodeCount === "number" ? `直近の本文読み込み ${formatCount(job.loadedEpisodeCount)}話` : null,
    typeof job.batchCount === "number" && job.batchCount > 0
      ? (typeof job.completedBatchCount === "number"
          ? `抽出バッチ ${formatCount(job.completedBatchCount)} / ${formatCount(job.batchCount)} 完了`
          : `抽出バッチ ${formatCount(job.batchCount)}件`)
      : null
  ].filter((item) => item !== null);
  return (
    <details className="ai-job-timing">
      <summary>所要時間の内訳{inProgress ? "（途中経過）" : ""}{total > 0 ? ` · 処理 ${formatStageDuration(total)}` : ""}</summary>
      {context.length > 0 ? <p>{context.join(" · ")}</p> : null}
      {rows.length > 0 ? (
        <dl>
          {rows.map(({ stage, label, ms }) => (
            <Fragment key={stage}>
              <dt className={ms === longest ? "is-longest" : undefined}>{label}{ms === longest ? "（最長）" : ""}</dt>
              <dd className={ms === longest ? "is-longest" : undefined}>{formatStageDuration(ms)}</dd>
            </Fragment>
          ))}
        </dl>
      ) : null}
      {hasTargetWait ? <p>生成対象の利用待ち（処理時間外） {formatStageDuration(targetWaitMs)}</p> : null}
      {inProgress ? <p>最後に進捗を記録した時点までの時間です。</p> : null}
      <p>キュー待ち・一時停止中は含みません。</p>
    </details>
  );
}

function formatCount(count: number): string {
  return count.toLocaleString("ja-JP");
}

function formatStageDuration(ms: number): string {
  if (ms < 1000) {
    return `${ms} ms`;
  }
  const seconds = Math.floor(ms / 1000);
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor(seconds / 60) % 60;
  const remainder = seconds % 60;
  return `${hours ? `${hours}時間` : ""}${hours || minutes ? `${minutes}分` : ""}${remainder}秒`;
}
