import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { ExtractionJobTiming } from "../src/features/ai-generation/ExtractionJobTiming";

describe("ExtractionJobTiming", () => {
  it("工程を並べ、最長の工程を示し、ロック待ちを合計から除く", () => {
    const html = renderToStaticMarkup(
      <ExtractionJobTiming
        job={{
          status: "completed",
          stageDurationsMs: { extraction: 500_000, loadingEpisodes: 48_000, targetWait: 12_000, discovery: 0 }
        }}
      />
    );
    expect(html).toContain("所要時間の内訳 · 処理 9分8秒");
    expect(html).toContain("人物・用語の抽出（最長）");
    expect(html).toContain("8分20秒");
    expect(html).toContain("生成対象の利用待ち（処理時間外） 12秒");
    expect(html).not.toContain("人物候補の探索");
    expect(html.indexOf("本文の読み込み")).toBeLessThan(html.indexOf("人物・用語の抽出"));
  });

  it("計測値がない古いジョブには内訳を出さない", () => {
    expect(renderToStaticMarkup(<ExtractionJobTiming job={{ status: "completed" }} />)).toBe("");
  });

  it.each(["running", "pausing"] as const)("%s のジョブは記録済みの途中経過を表示する", (status) => {
    const html = renderToStaticMarkup(<ExtractionJobTiming job={{ status, stageDurationsMs: { extraction: 1000 } }} />);
    expect(html).toContain("所要時間の内訳（途中経過） · 処理 1秒");
    expect(html).toContain("最後に進捗を記録した時点までの時間です。");
  });

  it("失敗までの時間と、目次上の対象話・実際の本文読み込み・バッチ進捗を表示する", () => {
    const html = renderToStaticMarkup(
      <ExtractionJobTiming job={{
        status: "failed",
        stageDurationsMs: { planningBatches: 320 },
        requestedUpToEpisodeIndex: "16818093082855575914",
        targetEpisodeNumber: 1991,
        loadedEpisodeCount: 500,
        batchCount: 37,
        completedBatchCount: 36
      }} />
    );
    expect(html).toContain("処理 320 ms");
    expect(html).toContain("本文のまとまりを準備（最長）");
    expect(html).toContain("対象 第1,991話まで · 直近の本文読み込み 500話 · 抽出バッチ 36 / 37 完了");
    expect(html).not.toContain("16818093082855575914");
  });

  it("掲載順が記録されていない旧ジョブでは、話IDを掲載順として扱わない", () => {
    const html = renderToStaticMarkup(<ExtractionJobTiming job={{
      status: "completed",
      stageDurationsMs: { setup: 120 },
      requestedUpToEpisodeIndex: "16818093082855575914"
    }} />);
    expect(html).toContain("対象話ID 16818093082855575914");
    expect(html).not.toContain("話まで");
  });
});
