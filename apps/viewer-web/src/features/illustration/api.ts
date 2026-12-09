import { requestJson } from "../../api/http";

type Character = { name: string; appearance: string; evidence?: string; evidenceEpisodeNumber?: number; profileAppearance?: string };

export type IllustrationPlan = {
  imageModel?: string;
  summary?: string;
  sourceEpisodeIndex?: string;
  scene: string;
  sceneKey?: string;
  prompt: string;
  characters: Character[];
};

export const illustrationStyles = {
  light_novel: "ライトノベル風",
  monochrome: "モノクロ挿絵風",
  watercolor: "水彩風",
  sumi_ink: "水墨画風",
  american_comic: "アメコミ風",
  oil_painting: "油彩風"
} as const;

export type IllustrationStyle = keyof typeof illustrationStyles;

export type Illustration = { assetId: string; memoId: string; scene?: string; summary?: string };

type IllustrationGallery = { assetId?: string; illustrations?: Illustration[] };

function illustrationPath(novelId: string, episodeIndex: string) {
  return `/api/library/novels/${encodeURIComponent(novelId)}/episodes/${encodeURIComponent(episodeIndex)}/illustration`;
}

export function getIllustration(novelId: string, episodeIndex: string, signal: AbortSignal) {
  return requestJson<IllustrationGallery>(
    illustrationPath(novelId, episodeIndex),
    { signal },
    "AI挿絵の取得に失敗しました。"
  );
}

export async function getIllustrationRecap(novelId: string, episodeIndex: string, signal: AbortSignal) {
  const result = await requestJson<Illustration | { assetId?: never }>(
    `${illustrationPath(novelId, episodeIndex)}/recap`,
    { signal },
    "前話の振り返りを取得できませんでした。"
  );
  return result.assetId ? result : null;
}

export function prepareIllustration(novelId: string, episodeIndex: string, signal: AbortSignal, recap: boolean) {
  return requestJson<IllustrationPlan>(
    `${illustrationPath(novelId, episodeIndex)}${recap ? "/recap" : ""}/plan`,
    { method: "POST", signal },
    "挿絵案を作れませんでした。"
  );
}

export function generateIllustration(novelId: string, episodeIndex: string, plan: IllustrationPlan, stylePreset: IllustrationStyle, signal: AbortSignal, recap: boolean) {
  return requestJson<Illustration>(
    `${illustrationPath(novelId, episodeIndex)}${recap ? "/recap" : ""}`,
    {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        ...(recap ? { summary: plan.summary, sourceEpisodeIndex: plan.sourceEpisodeIndex } : {}),
        scene: plan.scene,
        sceneKey: plan.sceneKey,
        prompt: plan.prompt,
        stylePreset,
        characters: plan.characters.map(({ name, appearance }) => ({ name, appearance }))
      }),
      signal
    },
    "AI挿絵を生成できませんでした。"
  );
}
