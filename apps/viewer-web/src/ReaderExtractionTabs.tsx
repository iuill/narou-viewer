const guideTabs = [
  ["characters", "人物"],
  ["terms", "用語"],
  ["world-map", "地図"]
] as const;

export type StoryGuideTab = typeof guideTabs[number][0];

type Props = {
  activeView: StoryGuideTab;
  onChange: (view: StoryGuideTab) => void;
};

export function ReaderExtractionTabs({ activeView, onChange }: Props) {
  return (
    <fieldset className="reader-extraction-tabs">
      <legend>作品ガイドの表示</legend>
      {guideTabs.map(([view, label]) => (
        <button
          aria-pressed={activeView === view}
          className={activeView === view ? "is-active" : undefined}
          key={view}
          onClick={() => onChange(view)}
          type="button"
        >
          {label}
        </button>
      ))}
    </fieldset>
  );
}
