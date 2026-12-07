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

  it("停止中に古い進捗段階を表示しない", () => {
    expect(formatExtractionJobStage({ status: "paused", progressStage: "batch" })).toBe("一時停止");
  });
});
