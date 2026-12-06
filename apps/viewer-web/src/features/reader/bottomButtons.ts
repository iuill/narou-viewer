export const READER_BOTTOM_BUTTONS = {
  home: "一覧へ戻る",
  "episode-previous": "前の話",
  "page-previous": "前のページ",
  "page-next": "次のページ",
  "episode-next": "次の話",
  "reader-ai": "読書AI",
  toc: "目次・検索",
  bookmark: "栞",
  characters: "人物・用語",
  memo: "作品メモ",
  illustration: "AI挿絵",
  speech: "読み上げ",
  settings: "読書設定",
  "experimental-font": "実験フォント",
  fullscreen: "フルスクリーン",
  info: "情報"
} as const;

export type ReaderBottomButton = keyof typeof READER_BOTTOM_BUTTONS;
export const READER_BOTTOM_BUTTON_IDS = Object.keys(READER_BOTTOM_BUTTONS) as ReaderBottomButton[];

const TOUCH_DEFAULTS: readonly ReaderBottomButton[] = ["home", "episode-previous", "episode-next", "reader-ai"];
const DESKTOP_DEFAULTS: readonly ReaderBottomButton[] = [
  "home", "episode-previous", "page-previous", "page-next", "episode-next", "reader-ai"
];

export function resolveReaderBottomButtons(
  buttons: ReaderBottomButton[] | null,
  isTouchDevice: boolean
): readonly ReaderBottomButton[] {
  return buttons ?? (isTouchDevice ? TOUCH_DEFAULTS : DESKTOP_DEFAULTS);
}

export function normalizeReaderBottomButtons(value: unknown): ReaderBottomButton[] | null {
  return Array.isArray(value) ? READER_BOTTOM_BUTTON_IDS.filter((id) => value.includes(id)) : null;
}
