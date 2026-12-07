import type { ExtractionJobSummary } from "./types";

const STAGE_LABELS: Record<string, string> = {
  queued: "生成の開始待ち",
  waitingToStart: "生成の開始待ち",
  waitingForOtherJob: "別の生成の完了待ち",
  waitingForRecovery: "生成履歴の復旧待ち",
  running: "実行中",
  preparing: "AI生成の設定を確認中",
  lockingTarget: "生成対象の利用待ち",
  checkingGenerationRange: "目次と生成済みの範囲を確認中",
  loadingEpisodes: "対象話の本文を読み込み中",
  planningBatches: "抽出する本文のまとまりを準備中",
  loadingCheckpoint: "再開用データを確認中",
  dispatchingDiscovery: "人物候補の探索開始待ち",
  discovery: "人物候補を探索中",
  collectingDiscovery: "人物候補を集約中",
  dispatchingBatches: "抽出バッチの開始待ち",
  batch: "人物・用語を抽出中",
  applyingBatch: "このバッチの人物・用語を統合中",
  batchComplete: "抽出バッチを完了",
  savingCheckpoint: "再開用データを保存中",
  collectingBatches: "各バッチの抽出結果を集約中",
  // 名寄せの進捗を細分化する前のジョブ履歴の表示用。
  resolvingIdentities: "同じ人物か確認中（名寄せ）",
  preparingIdentityResolution: "名寄せの判定を準備中",
  awaitingIdentityResolution: "名寄せのAI応答待ち（一括判定）",
  planningIdentityGroups: "名寄せ候補をグループ分け中",
  resolvingIdentityGroups: "名寄せ中（グループ別）",
  mergingCharacters: "同じ人物の情報を統合中",
  correctingCharacters: "人物情報の表記や内容を補正中",
  mergingTerms: "重複する用語と説明を統合中",
  reusingCharacterIds: "再生成した人物を既存の人物と照合中",
  checkingEpisodeOrder: "保存前に目次を再確認中",
  // SQLite 切り替え前のジョブ履歴の表示用。
  savingTerms: "用語一覧を保存中",
  refreshingList: "生成済みの人物一覧を再構築中",
  savingCharacters: "人物・用語を保存中",
  recordingUsage: "AIの利用履歴を記録中",
  cleaningCheckpoint: "再開用データを片付け中",
  removingStaleEntries: "削除された話の抽出結果を整理中",
  completed: "完了",
  failed: "失敗",
  incompatible: "互換性なし・要復旧",
  recovered: "再開待ち",
  pausing: "停止処理中",
  paused: "一時停止",
  interrupted: "中断・再開可能",
  canceled: "取消済み"
};

const STAGE_PROGRESS_UNITS: Record<string, string> = {
  loadingEpisodes: "話",
  planningBatches: "チャンク",
  dispatchingDiscovery: "バッチ",
  discovery: "バッチ",
  resolvingIdentityGroups: "グループ"
};

export function formatExtractionJobStage(
  job: Pick<ExtractionJobSummary, "status" | "progressStage" | "stageProgress">
): string {
  const { status, progressStage, stageProgress } = job;
  if ((status === "queued" || status === "running") && progressStage && STAGE_LABELS[progressStage]) {
    const label = STAGE_LABELS[progressStage];
    const unit = STAGE_PROGRESS_UNITS[progressStage];
    if (status === "running" && unit && stageProgress && stageProgress.total > 0) {
      const { completed, total } = stageProgress;
      return `${label} · ${completed.toLocaleString("ja-JP")} / ${total.toLocaleString("ja-JP")} ${unit}`;
    }
    return label;
  }
  return STAGE_LABELS[status] ?? status;
}
