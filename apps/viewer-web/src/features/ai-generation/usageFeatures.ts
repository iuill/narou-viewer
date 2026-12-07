import type { AiUsageFeatureSummary } from "./types";

export const aiUsageFeatureGroups = [
  { id: "reader", label: "読書AI", features: ["reader_assistant"] },
  { id: "extraction", label: "人物・用語の抽出", features: ["extraction"] },
  { id: "proofread", label: "AI校正", features: ["reader_proofread"] },
  { id: "map", label: "地図", features: ["world_map_spec", "world_map_prompt", "world_map_image"] },
  { id: "illustration", label: "AI挿絵", features: ["episode_illustration_plan", "episode_illustration_image"] }
] as const;

export function getAiUsageFeatureGroup(feature: string) {
  const normalized = feature === "reader-assistant" ? "reader_assistant" : feature;
  return aiUsageFeatureGroups.find(({ features }) => features.some((value) => value === normalized));
}

export function summarizeAiUsageFeatures(byFeature: Record<string, AiUsageFeatureSummary> = {}) {
  const totals = new Map<string, AiUsageFeatureSummary>();
  for (const [feature, summary] of Object.entries(byFeature)) {
    const label = getAiUsageFeatureGroup(feature)?.label ?? "その他";
    const total = totals.get(label) ?? { runCount: 0, requestCount: 0, totalTokens: 0, totalCost: 0 };
    totals.set(label, {
      runCount: total.runCount + summary.runCount,
      requestCount: total.requestCount + summary.requestCount,
      totalTokens: total.totalTokens + summary.totalTokens,
      totalCost: total.totalCost + summary.totalCost
    });
  }
  return totals;
}
