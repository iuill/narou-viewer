import { describe, expect, it } from "vitest";
import { formatExtractionJobStage } from "../src/features/extraction/jobStage";

describe("formatExtractionJobStage", () => {
  it("別ジョブ待ちと未着手の待機を区別する", () => {
    expect(formatExtractionJobStage({ status: "queued", progressStage: "waitingForOtherJob" })).toBe("別の生成の完了待ち");
    expect(formatExtractionJobStage({ status: "queued" })).toBe("生成の開始待ち");
  });

  it("名寄せと用語の統合・保存を区別する", () => {
    expect(formatExtractionJobStage({ status: "running", progressStage: "resolvingIdentities" })).toContain("名寄せ");
    expect(formatExtractionJobStage({ status: "running", progressStage: "mergingTerms" })).toBe("重複する用語と説明を統合中");
    expect(formatExtractionJobStage({ status: "running", progressStage: "savingTerms" })).toBe("用語一覧を保存中");
  });

  it.each([
    ["loadingEpisodes", 840, 2000, "対象話の本文を読み込み中 · 840 / 2,000 話"],
    ["planningBatches", 0, 480, "抽出する本文のまとまりを準備中 · 0 / 480 チャンク"],
    ["discovery", 12, 40, "人物候補を探索中 · 12 / 40 バッチ"],
    ["resolvingIdentityGroups", 24, 87, "名寄せ中（グループ別） · 24 / 87 グループ"]
  ])("実行中の段階 %s では処理の単位と件数を表示する", (progressStage, completed, total, label) => {
    expect(formatExtractionJobStage({ status: "running", progressStage, stageProgress: { completed, total } })).toBe(label);
  });

  it("一括の名寄せは件数を付けずにAIの応答待ちを表示する", () => {
    expect(formatExtractionJobStage({ status: "running", progressStage: "awaitingIdentityResolution" })).toBe("名寄せのAI応答待ち（一括判定）");
  });

  it("件数が未取得なら段階名だけを表示する", () => {
    expect(formatExtractionJobStage({ status: "running", progressStage: "loadingEpisodes" })).toBe("対象話の本文を読み込み中");
  });

  it("停止中に古い進捗段階や件数を表示しない", () => {
    expect(formatExtractionJobStage({
      status: "paused", progressStage: "loadingEpisodes", stageProgress: { completed: 4, total: 10 }
    })).toBe("一時停止");
  });
});
