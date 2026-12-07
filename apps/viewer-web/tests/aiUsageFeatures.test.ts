import { expect, it } from "vitest";
import { getAiUsageFeatureGroup, summarizeAiUsageFeatures } from "../src/features/ai-generation/usageFeatures";

it("groups map stages and old reader assistant usage with the current features", () => {
  const item = { runCount: 1, requestCount: 2, totalTokens: 30, totalCost: 4 };
  const totals = summarizeAiUsageFeatures({
    reader_assistant: item, "reader-assistant": item, world_map_prompt: item, world_map_image: item
  });
  const sum = { runCount: 2, requestCount: 4, totalTokens: 60, totalCost: 8 };
  expect(totals.get("読書AI")).toEqual(sum);
  expect(totals.get("地図")).toEqual(sum);
  expect(getAiUsageFeatureGroup("episode_illustration_image")?.label).toBe("AI挿絵");
});
