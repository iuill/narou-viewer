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

  it("古いジョブや実行中のジョブに内訳を出さない", () => {
    expect(renderToStaticMarkup(<ExtractionJobTiming job={{ status: "completed" }} />)).toBe("");
    expect(renderToStaticMarkup(<ExtractionJobTiming job={{ status: "running", stageDurationsMs: { extraction: 1000 } }} />)).toBe("");
  });

  it("失敗したジョブは失敗までの時間を表示する", () => {
    const html = renderToStaticMarkup(
      <ExtractionJobTiming job={{ status: "failed", stageDurationsMs: { planningBatches: 320 } }} />
    );
    expect(html).toContain("処理 320 ms");
    expect(html).toContain("本文のまとまりを準備（最長）");
  });
});
