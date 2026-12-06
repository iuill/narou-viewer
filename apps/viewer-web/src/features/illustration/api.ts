import { requestJson } from "../../api/http";

type Character = { name: string; appearance: string; evidence?: string; evidenceEpisodeNumber?: number; profileAppearance?: string };

export type IllustrationPlan = {
  scene: string;
  prompt: string;
  characters: Character[];
};

type Illustration = { assetId?: string };

function illustrationPath(novelId: string, episodeIndex: string) {
  return `/api/library/novels/${encodeURIComponent(novelId)}/episodes/${encodeURIComponent(episodeIndex)}/illustration`;
}

export function getIllustration(novelId: string, episodeIndex: string, signal: AbortSignal) {
  return requestJson<Illustration>(
    illustrationPath(novelId, episodeIndex),
    { signal },
    "AI挿絵の取得に失敗しました。"
  );
}

export function prepareIllustration(novelId: string, episodeIndex: string, signal: AbortSignal) {
  return requestJson<IllustrationPlan>(
    `${illustrationPath(novelId, episodeIndex)}/plan`,
    { method: "POST", signal },
    "挿絵案を作れませんでした。"
  );
}

export function generateIllustration(novelId: string, episodeIndex: string, plan: IllustrationPlan, signal: AbortSignal) {
  return requestJson<Required<Illustration>>(
    illustrationPath(novelId, episodeIndex),
    {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        ...plan,
        characters: plan.characters.map(({ name, appearance }) => ({ name, appearance }))
      }),
      signal
    },
    "AI挿絵を生成できませんでした。"
  );
}
